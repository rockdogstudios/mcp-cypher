package book

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"syscall"

	sqlite "github.com/mattn/go-sqlite3"
)

// AdminOptions addresses one fenced installation and a distinct destination.
type AdminOptions struct{ Database, Owner, Source, Endpoint, Output, Checkpoint, Digest, Into string }

type admin struct {
	root string
	cred Credential
	opt  AdminOptions
}

func Administer(action, root string, cred Credential, opt AdminOptions) (out string, err error) {
	// Book's wire and SQL helpers signal validation failures with a typed panic.
	defer func() {
		if p := recover(); p != nil {
			if f, ok := p.(failure); ok {
				err = fmt.Errorf("offline operation rejected (%d)", f.code)
				return
			}
			panic(p)
		}
	}()
	if opt.Owner == "" {
		return "", errors.New("owner ID required")
	}
	a := admin{root, cred, opt}
	switch action {
	case "backup":
		return a.backup()
	case "restore":
		return a.restore()
	case "migrate", "move-endpoint":
		return a.stage(action)
	case "rotate":
		key, e := cred("owner-storage-key")
		if e != nil {
			return "", e
		}
		defer clear(key)
		b, e := a.open(opt.Database, key, false)
		if e != nil {
			return "", e
		}
		defer b.Close()
		b.checkedIdentity()
		return string(encode(b.rotate())), nil
	default:
		return "", errors.New("unknown offline storage action")
	}
}

func privateDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) || !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errors.New("absolute private owned directory required")
	}
	return nil
}

func digest(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), e
}

func noSidecars(path string) error {
	for _, s := range []string{"-journal", "-wal", "-shm"} {
		if _, err := os.Lstat(path + s); !os.IsNotExist(err) {
			return errors.New("fence database writers and resolve SQLite sidecars")
		}
	}
	return nil
}

func (a admin) open(path string, key []byte, create bool) (*Book, error) {
	if create {
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if e != nil {
			return nil, e
		}
		if e = f.Close(); e != nil {
			return nil, e
		}
	}
	db, lock, e := database(path, key, create)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	b := &Book{db: db, lock: lock, owner: a.opt.Owner, credentials: a.cred}
	if b.wire, e = compile(a.root, "wire.schema.json"); e == nil {
		b.migration, e = compile(a.root, "endpoint-migration-v1.schema.json")
	}
	if e != nil {
		b.Close()
		return nil, e
	}
	return b, nil
}

func (b *Book) checkedIdentity() object {
	check(number(required(b.db, "SELECT COUNT(*) AS n FROM identity"), "n") == 1)
	i := b.identity(b.db)
	b.validate(i, "identity")
	return i
}

func integrity(db *sql.DB, schema string, encrypted bool) error {
	for _, pragma := range []string{"integrity_check", "foreign_key_check", "cipher_integrity_check"} {
		if !encrypted && pragma == "cipher_integrity_check" {
			continue
		}
		r, e := db.Query("PRAGMA " + schema + "." + pragma)
		if e != nil {
			return e
		}
		ok := true
		if pragma == "integrity_check" {
			var result string
			ok = r.Next() && r.Scan(&result) == nil && result == "ok"
		}
		ok = ok && !r.Next() && r.Err() == nil
		r.Close()
		if !ok {
			return errors.New("database integrity check failed")
		}
	}
	return nil
}

const sqliteHeader = "SQLite format 3\x00"

// Copy a fenced file into a new encrypted destination.
func importDatabase(dst *sql.DB, path string, sourceKey []byte) error {
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1"}
	if sourceKey != nil {
		if len(sourceKey) != 32 {
			return errors.New("invalid storage key")
		}
		return copyEncrypted(dst, u.String(), "x'"+hex.EncodeToString(sourceKey)+"'")
	}
	if _, err := dst.Exec("ATTACH DATABASE ? AS archived KEY ''", u.String()); err != nil {
		return err
	}
	if err := integrity(dst, "archived", false); err != nil {
		return err
	}
	if e := exportLegacy(dst, "main", "archived"); e != nil {
		return e
	}
	if _, e := dst.Exec("DETACH DATABASE archived"); e != nil {
		return e
	}
	return integrity(dst, "main", true)
}

// sqlcipher_export copies the user tables but omits header metadata and can
// regenerate AUTOINCREMENT high-water marks as it inserts historical rows.
func exportLegacy(db *sql.DB, to, from string) error {
	if _, err := db.Exec("SELECT sqlcipher_export(?,?)", to, from); err != nil {
		return err
	}
	var sequences int
	if err := db.QueryRow("SELECT count(*) FROM " + from + ".sqlite_schema WHERE name='sqlite_sequence'").Scan(&sequences); err != nil {
		return err
	}
	if sequences > 0 {
		if _, err := db.Exec("DELETE FROM " + to + ".sqlite_sequence"); err != nil {
			return err
		}
		if _, err := db.Exec("INSERT INTO " + to + ".sqlite_sequence SELECT * FROM " + from + ".sqlite_sequence"); err != nil {
			return err
		}
	}
	for _, pragma := range []string{"user_version", "application_id"} {
		var value int32
		if err := db.QueryRow("PRAGMA " + from + "." + pragma).Scan(&value); err != nil {
			return err
		}
		if _, err := db.Exec(fmt.Sprintf("PRAGMA %s.%s=%d", to, pragma, value)); err != nil {
			return err
		}
	}
	return nil
}

// Deserialize a historical cleartext snapshot on an unkeyed in-memory main
// connection. Deserializing an attachment on a keyed connection inherits its
// codec. Only the attached, explicitly keyed destination can reach disk.
func importLegacyImage(path string, key, image []byte) error {
	src, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		return err
	}
	defer src.Close()
	src.SetMaxOpenConns(1)
	if _, err = src.Exec("PRAGMA temp_store=MEMORY"); err != nil {
		return err
	}
	conn, err := src.Conn(context.Background())
	if err != nil {
		return err
	}
	err = conn.Raw(func(raw any) error { return raw.(*sqlite.SQLiteConn).Deserialize(image, "main") })
	conn.Close()
	if err != nil {
		return err
	}
	if err = integrity(src, "main", false); err != nil {
		return err
	}
	if _, err = src.Exec("ATTACH DATABASE ? AS restored KEY ?", path, "x'"+hex.EncodeToString(key)+"'"); err != nil {
		return err
	}
	if err = exportLegacy(src, "restored", "main"); err != nil {
		return err
	}
	return integrity(src, "restored", true)
}

// SQLite's online backup API preserves page contents (including rowids and
// header pragmas) while SQLCipher re-encrypts each page for the new key.
func copyEncrypted(dst *sql.DB, uri, key string) error {
	src, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		return err
	}
	defer src.Close()
	src.SetMaxOpenConns(1)
	if _, err = src.Exec("ATTACH DATABASE ? AS archived KEY ?", uri, key); err != nil {
		return err
	}
	if err = integrity(src, "archived", true); err != nil {
		return err
	}
	out, err := dst.Conn(context.Background())
	if err != nil {
		return err
	}
	defer out.Close()
	in, err := src.Conn(context.Background())
	if err != nil {
		return err
	}
	defer in.Close()
	return out.Raw(func(dest any) error {
		return in.Raw(func(source any) error {
			copy, err := dest.(*sqlite.SQLiteConn).Backup("main", source.(*sqlite.SQLiteConn), "archived")
			if err != nil {
				return err
			}
			done, stepErr := copy.Step(-1)
			finishErr := copy.Finish()
			if stepErr != nil {
				return stepErr
			}
			if !done {
				return errors.New("source database busy")
			}
			return finishErr
		})
	})
}

// Apply historical schema additions only to a private, disposable copy.
func (a admin) upgrade(b *Book) error {
	for _, m := range []struct{ file, table string }{{"key-lifecycle-v1", ""}, {"inbox-v1", "inbox_arrivals"}, {"black-book-v1", "message_arrivals"}, {"invitation-ref-v1", ""}, {"endpoint-migration-v1", ""}} {
		if m.table != "" && one(b.db, "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", m.table) != nil {
			continue
		}
		data, e := os.ReadFile(filepath.Join(a.root, "schema", m.file+".sql"))
		if e != nil {
			return e
		}
		if m.table == "message_arrivals" {
			if _, e = b.db.Exec("PRAGMA foreign_keys=OFF"); e != nil {
				return e
			}
		}
		if _, e = b.db.Exec(string(data)); e != nil {
			return e
		}
		if _, e = b.db.Exec("PRAGMA foreign_keys=ON"); e != nil {
			return e
		}
	}
	if e := migrateInvitationLifetime(b.db, a.root); e != nil {
		return e
	}
	if e := migrateEvents(b.db, a.root); e != nil {
		return e
	}
	return integrity(b.db, "main", true)
}

func fence(path string) (*os.File, error) {
	if e := privatePath(path); e != nil {
		return nil, e
	}
	if e := noSidecars(path); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, errors.New("source database in use")
	}
	return f, nil
}

func (a admin) stage(action string) (string, error) {
	o := a.opt
	if e := privateDir(filepath.Dir(o.Database)); e != nil {
		return "", e
	}
	src, e := fence(o.Source)
	if e != nil {
		return "", e
	}
	defer src.Close()
	head := make([]byte, 16)
	if _, e = io.ReadFull(src, head); e != nil {
		return "", e
	}
	legacy := action == "migrate"
	if legacy != (string(head) == sqliteHeader) {
		return "", errors.New("unexpected source database format")
	}
	before, e := digest(o.Source)
	if e != nil {
		return "", e
	}
	dir, e := os.MkdirTemp(filepath.Dir(o.Database), ".cypher-migrate-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	stage := filepath.Join(dir, "owner.sqlite")
	key, e := a.cred("owner-storage-key")
	if e != nil {
		return "", e
	}
	defer clear(key)
	b, e := a.open(stage, key, true)
	if e != nil {
		return "", e
	}
	defer b.Close()
	sourceKey := key
	if legacy {
		sourceKey = nil
	}
	if e = importDatabase(b.db, o.Source, sourceKey); e != nil {
		return "", e
	}
	i := b.checkedIdentity()
	b.currentKey(i)
	if e = a.upgrade(b); e != nil {
		return "", e
	}
	result := o.Owner
	if !legacy {
		result = string(encode(b.move(o.Endpoint)))
	}
	if e = integrity(b.db, "main", true); e != nil {
		return "", e
	}
	after, e := digest(o.Source)
	if e != nil || before != after || noSidecars(o.Source) != nil {
		return "", errors.New("source changed during offline operation")
	}
	if e = b.db.Close(); e != nil {
		return "", e
	}
	b.db = nil
	if e = b.lock.Close(); e != nil {
		return "", e
	}
	b.lock = nil
	return result, os.Link(stage, o.Database)
}
