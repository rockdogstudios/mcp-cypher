package book

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/fernet/fernet-go"
	"github.com/youmark/pkcs8"
)

const snapshotPrefix = "cypher-sqlcipher-checkpoint-v1\x00"

func (a admin) vault() (*fernet.Key, error) {
	raw, e := a.cred("recovery-vault-key")
	if e != nil {
		return nil, e
	}
	defer clear(raw)
	k, e := base64.URLEncoding.DecodeString(string(raw))
	if e != nil || len(k) != 32 {
		return nil, errors.New("invalid recovery vault key")
	}
	defer clear(k)
	key := new(fernet.Key)
	copy(key[:], k)
	return key, nil
}

func matchesKey(i object, key ed25519.PrivateKey, der []byte) bool {
	cert, e := x509.ParseCertificate(der)
	if e != nil {
		return false
	}
	pub, ok := cert.PublicKey.(ed25519.PublicKey)
	return ok && base(pub) == text(i, "public_key") && pub.Equal(key.Public())
}

func (a admin) backup() (string, error) {
	o := a.opt
	if e := privateDir(filepath.Dir(o.Output)); e != nil {
		return "", e
	}
	src, e := fence(o.Database)
	if e != nil {
		return "", e
	}
	defer src.Close()
	original, e := digest(o.Database)
	if e != nil {
		return "", e
	}
	dir, e := os.MkdirTemp(filepath.Dir(o.Output), ".cypher-backup-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	key, e := a.cred("owner-storage-key")
	if e != nil {
		return "", e
	}
	defer clear(key)
	once := make([]byte, 32)
	if _, e = rand.Read(once); e != nil {
		return "", e
	}
	defer clear(once)
	snapshot := filepath.Join(dir, "snapshot")
	b, e := a.open(snapshot, once, true)
	if e != nil {
		return "", e
	}
	defer b.Close()
	if e = importDatabase(b.db, o.Database, key); e != nil {
		return "", e
	}
	identity := b.checkedIdentity()
	signing, der := b.readKey(number(identity, "key_version"))
	defer clear(signing)
	if !matchesKey(identity, signing, der) {
		return "", errors.New("current signing credentials required")
	}
	if e = b.db.Close(); e != nil {
		return "", e
	}
	data, e := os.ReadFile(snapshot)
	if e != nil {
		return "", e
	}
	vault, e := a.vault()
	if e != nil {
		return "", e
	}
	defer clear(vault[:])
	payload := append([]byte(snapshotPrefix), once...)
	payload = append(payload, data...)
	defer clear(payload)
	sealed, e := fernet.EncryptAndSign(payload, vault)
	if e != nil {
		return "", e
	}
	pass, e := a.cred("recovery-passphrase")
	if e != nil {
		return "", e
	}
	defer clear(pass)
	if len(pass) < 16 {
		return "", errors.New("recovery passphrase requires at least 16 bytes")
	}
	opts := pkcs8.Opts{Cipher: pkcs8.AES256CBC, KDFOpts: pkcs8.PBKDF2Opts{SaltSize: 16, IterationCount: 600000, HMACHash: crypto.SHA256}}
	wrapped, e := pkcs8.MarshalPrivateKey(signing, pass, &opts)
	if e != nil {
		return "", e
	}
	path := filepath.Join(dir, "checkpoint.zip")
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for _, part := range []struct {
		name string
		data []byte
	}{{"identity.json", encode(identity)}, {"client.der", der}, {"signing.pk8", pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: wrapped})}, {"database.fernet", sealed}} {
		entry, e := z.CreateHeader(&zip.FileHeader{Name: part.name, Method: zip.Store})
		if e != nil {
			return "", e
		}
		if _, e = entry.Write(part.data); e != nil {
			return "", e
		}
	}
	if e = z.Close(); e != nil {
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	hash, e := digest(path)
	if e != nil {
		return "", e
	}
	if after, e := digest(o.Database); e != nil || after != original || noSidecars(o.Database) != nil {
		return "", errors.New("source changed during backup")
	}
	return hash, os.Link(path, o.Output)
}

func readCheckpoint(path, trusted string) (map[string][]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	h := sha256.New()
	size, e := io.Copy(h, f)
	if e != nil {
		return nil, e
	}
	if hex.EncodeToString(h.Sum(nil)) != trusted {
		return nil, errors.New("checkpoint digest mismatch")
	}
	z, e := zip.NewReader(f, size)
	if e != nil {
		return nil, e
	}
	limits := map[string]uint64{"identity.json": 65536, "client.der": 65536, "signing.pk8": 65536, "database.fernet": uint64(size)}
	if len(z.File) != len(limits) {
		return nil, errors.New("invalid checkpoint inventory")
	}
	parts := make(map[string][]byte)
	for _, item := range z.File {
		limit, ok := limits[item.Name]
		if !ok || item.UncompressedSize64 > limit {
			return nil, errors.New("invalid checkpoint member")
		}
		delete(limits, item.Name)
		reader, e := item.Open()
		if e != nil {
			return nil, e
		}
		data, e := io.ReadAll(io.LimitReader(reader, int64(item.UncompressedSize64)+1))
		reader.Close()
		if e != nil || uint64(len(data)) != item.UncompressedSize64 {
			return nil, errors.New("damaged checkpoint member")
		}
		parts[item.Name] = data
	}
	return parts, nil
}

func (a admin) restore() (string, error) {
	o := a.opt
	if e := privateDir(o.Into); e != nil {
		return "", e
	}
	parts, e := readCheckpoint(o.Checkpoint, o.Digest)
	if e != nil {
		return "", e
	}
	identity, e := parse(parts["identity.json"])
	if e != nil || text(identity, "id") != o.Owner {
		return "", errors.New("checkpoint owner mismatch")
	}
	wrapped, rest := pem.Decode(parts["signing.pk8"])
	if wrapped == nil || wrapped.Type != "ENCRYPTED PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return "", errors.New("expected encrypted PKCS#8")
	}
	pass, e := a.cred("recovery-passphrase")
	if e != nil {
		return "", e
	}
	defer clear(pass)
	priv, e := pkcs8.ParsePKCS8PrivateKey(wrapped.Bytes, pass)
	if e != nil {
		return "", errors.New("cannot unwrap checkpoint signing key")
	}
	signing, ok := priv.(ed25519.PrivateKey)
	if !ok || !matchesKey(identity, signing, parts["client.der"]) {
		return "", errors.New("signing identity mismatch")
	}
	defer clear(signing)
	vault, e := a.vault()
	if e != nil {
		return "", e
	}
	defer clear(vault[:])
	payload := fernet.VerifyAndDecrypt(parts["database.fernet"], 0, []*fernet.Key{vault})
	defer clear(payload)
	dir, e := os.MkdirTemp(o.Into, "cypher-restored-")
	if e != nil {
		return "", e
	}
	success := false
	defer func() {
		if !success {
			os.RemoveAll(dir)
		}
	}()
	key, e := a.cred("owner-storage-key")
	if e != nil {
		return "", e
	}
	defer clear(key)
	ownerPath := filepath.Join(dir, "owner.sqlite")
	var b *Book
	switch {
	case bytes.HasPrefix(payload, []byte(snapshotPrefix)) && len(payload) > len(snapshotPrefix)+32:
		b, e = a.open(ownerPath, key, true)
		if e != nil {
			return "", e
		}
		defer b.Close()
		data := payload[len(snapshotPrefix):]
		path := filepath.Join(dir, "snapshot")
		if e = os.WriteFile(path, data[32:], 0600); e == nil {
			e = importDatabase(b.db, path, data[:32])
		}
		if e == nil {
			e = os.Remove(path)
		}
	case bytes.HasPrefix(payload, []byte(sqliteHeader)):
		// Populate the encrypted file before opening it under flock so no two
		// SQLite connections hold the same path concurrently.
		if e = importLegacyImage(ownerPath, key, payload); e == nil {
			b, e = a.open(ownerPath, key, false)
			if e == nil {
				defer b.Close()
			}
		}
	default:
		return "", errors.New("invalid checkpoint envelope")
	}
	if e != nil {
		return "", e
	}
	if !same(identity, b.checkedIdentity()) {
		return "", errors.New("checkpoint identity differs from database")
	}
	if e = a.upgrade(b); e != nil {
		return "", e
	}
	keys := filepath.Join(dir, "credentials")
	if e = os.Mkdir(keys, 0700); e != nil {
		return "", e
	}
	prefix := filepath.Join(keys, fmt.Sprintf("identity-%d", number(identity, "key_version")))
	raw, e := x509.MarshalPKCS8PrivateKey(signing)
	if e != nil {
		return "", e
	}
	defer clear(raw)
	if e = os.WriteFile(prefix+".key", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}), 0600); e != nil {
		return "", e
	}
	if e = os.WriteFile(prefix+".der", parts["client.der"], 0600); e != nil {
		return "", e
	}
	if e = b.db.Close(); e != nil {
		return "", e
	}
	b.db = nil
	if e = b.lock.Close(); e != nil {
		return "", e
	}
	b.lock = nil
	success = true
	return dir, nil
}
