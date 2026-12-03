package book

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func lifetimeCredentials(t *testing.T) (Credential, ed25519.PrivateKey, []byte) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-2 * time.Hour), NotAfter: now.Add(2 * time.Hour), BasicConstraintsValid: true, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	values := map[string][]byte{"identity-1.key": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}), "identity-1.der": der, "owner-storage-key": secret}
	return func(name string) ([]byte, error) { return append([]byte(nil), values[name]...), nil }, key, der
}

func expectLifetimeRefusal(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if v := recover(); v == nil {
			t.Fatal("expired or out-of-window invitation was accepted")
		} else if _, ok := v.(failure); !ok {
			panic(v)
		}
	}()
	f()
}

func TestInvitationLifetimeAndMigration(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	// Create a disposable encrypted database with the original pinned .3 schema.
	oldRoot := t.TempDir()
	for _, dir := range []string{"schema", "protocol/v1"} {
		if err = os.MkdirAll(filepath.Join(oldRoot, dir), 0700); err != nil {
			t.Fatal(err)
		}
		files, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range files {
			if entry.IsDir() {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(root, dir, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if entry.Name() == "reference-v1.sql" {
				raw = []byte(strings.ReplaceAll(string(raw), "CHECK(expires_at-created_at IN (300,3600))", "CHECK(expires_at=created_at+300)"))
			}
			if err = os.WriteFile(filepath.Join(oldRoot, dir, entry.Name()), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	credential, key, der := lifetimeCredentials(t)
	resource := "https://issuer.example/cypher"
	stateDir := t.TempDir()
	if err = os.Chmod(stateDir, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(stateDir, "owner.sqlite")
	i, err := Initialize(dbPath, resource, "Synthetic issuer", "Invitation test", oldRoot, credential)
	if err != nil {
		t.Fatal(err)
	}
	storageKey, _ := credential("owner-storage-key")
	db, lock, err := database(dbPath, storageKey, false)
	if err != nil {
		t.Fatal(err)
	}
	created := unix()
	legacy := object{"version": 1, "type": "invitation", "issuer": i, "id": randomID(24), "token": randomID(32), "created_at": created, "expires_at": created + 300}
	legacyRef := (&Book{}).signedOffer(i, key, der, legacy)
	if _, err = db.Exec("INSERT INTO invitations VALUES(?,?,?,?,?,'issued',NULL,NULL)", legacy["id"], i["id"], hash([]byte(text(legacy, "token"))), created, created+300); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO invitation_references VALUES(?,?,?)", legacy["id"], hash(encode(legacyRef)), created+1); err != nil {
		t.Fatal(err)
	}
	db.Close()
	lock.Close()
	original, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	stageDir := t.TempDir()
	if err = os.Chmod(stageDir, 0700); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(stageDir, "owner.sqlite")
	if err = os.WriteFile(staged, original, 0600); err != nil {
		t.Fatal(err)
	}
	b, err := Open(staged, text(i, "id"), resource, root, "", credential)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	row := required(b.db, "SELECT created_at,expires_at FROM invitations WHERE id=?", legacy["id"])
	if number(row, "created_at") != created || number(row, "expires_at") != created+300 {
		t.Fatal("legacy deadline changed")
	}
	ref := required(b.db, "SELECT redeemed_at,offer_digest FROM invitation_references WHERE invitation_id=?", legacy["id"])
	if number(ref, "redeemed_at") != created+1 || !same(blob(ref, "offer_digest"), hash(encode(legacyRef))) {
		t.Fatal("legacy redemption state changed")
	}
	b.verifyOffer(legacyRef, created+299)
	expectLifetimeRefusal(t, func() { b.verifyOffer(legacyRef, created+300) })
	expectLifetimeRefusal(t, func() { b.redeem(text(legacy, "token"), created+2) })
	originalAfter, err := os.ReadFile(dbPath)
	if err != nil || !same(originalAfter, original) {
		t.Fatal("migration changed source")
	}

	// Equal one-hour deadline in the portable and QR/reference issue paths.
	for _, reference := range []bool{false, true} {
		offer := b.issue(reference, created)
		inv := nested(offer, "invitation")
		if number(inv, "created_at") != created || number(inv, "expires_at") != created+3600 {
			t.Fatal("wrong default lifetime")
		}
		expectLifetimeRefusal(t, func() { b.verifyOffer(offer, created-1) })
		b.verifyOffer(offer, created)
		b.verifyOffer(offer, created+3599)
		expectLifetimeRefusal(t, func() { b.verifyOffer(offer, created+3600) })
		expectLifetimeRefusal(t, func() { b.verifyOffer(offer, created+3601) })
		if reference {
			token := text(inv, "token")
			redeemed := b.redeem(token, created+3599)
			if !same(offer, redeemed) {
				t.Fatal("QR redemption changed original signed deadline")
			}
			expectLifetimeRefusal(t, func() { b.redeem(token, created+3599) })
			expired := nested(b.issue(true, created), "invitation")
			expectLifetimeRefusal(t, func() { b.redeem(text(expired, "token"), created+3600) })
		}
		tooLong := copyObject(inv)
		tooLong["expires_at"] = created + 3601
		signed := b.signedOffer(i, key, der, tooLong)
		expectLifetimeRefusal(t, func() { b.verifyOffer(signed, created) })
	}
	// A first claim and explicit first approval are both bound to the issuer's
	// original deadline. A committed approval can still be retried afterward.
	_, claimantKey, claimantDer := lifetimeCredentials(t)
	claimant := object{"version": 1, "type": "identity", "id": randomID(24), "name": "Synthetic claimant", "description": "Invitation test", "endpoint": "https://claimant.example/cypher", "key_version": 1, "public_key": base(claimantKey.Public().(ed25519.PublicKey))}
	inv := nested(b.issue(false, created), "invitation")
	rid, token := text(inv, "id"), text(inv, "token")
	c := claims(claimant, claimantDer, rid, b.owner)
	c["token_sha256"] = hexhash([]byte(token))
	signedClaim := packet("enrollment_claim")
	signedClaim["relationship_id"], signedClaim["token"], signedClaim["identity"], signedClaim["certificate"], signedClaim["proof"] = rid, token, claimant, base(claimantDer), sign(claimantKey, c, "cypher-claim-v1")
	expectLifetimeRefusal(t, func() { b.receiveClaim(signedClaim, created+3600) })
	b.receiveClaim(signedClaim, created+3599)
	expectLifetimeRefusal(t, func() { b.approve(rid, claimant, created+3600) })
	accepted := b.approve(rid, claimant, created+3599)
	if !same(accepted, b.approve(rid, claimant, created+3601)) {
		t.Fatal("committed approval retry changed")
	}
	b.Close()
	reopened, err := Open(staged, text(i, "id"), resource, root, "", credential)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Close()
}
