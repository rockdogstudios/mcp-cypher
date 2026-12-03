package book

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestDurableEventRetentionAndRollback(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	credential, _, _ := lifetimeCredentials(t)
	dir := t.TempDir()
	if err = os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "owner.sqlite")
	resource := "https://events.example/cypher"
	identity, err := Initialize(path, resource, "Synthetic", "Events test", root, credential)
	if err != nil {
		t.Fatal(err)
	}
	open := func() *Book {
		t.Helper()
		b, err := Open(path, text(identity, "id"), resource, root, "", credential)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// Simulate a pre-event database without fabricating history during upgrade.
	dbKey, err := credential("owner-storage-key")
	if err != nil {
		t.Fatal(err)
	}
	db, lock, err := database(path, dbKey, false)
	clear(dbKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, trigger := range rows(db, "SELECT name FROM sqlite_master WHERE type='trigger' AND name LIKE 'owner_event%'") {
		exec(db, "DROP TRIGGER "+text(trigger, "name"))
	}
	exec(db, "DROP TABLE owner_events")
	legacyID := randomID(24)
	exec(db, "INSERT INTO invitations VALUES(?,?,?,?,?,'issued',NULL,NULL)", legacyID, identity["id"], hash([]byte(randomID(32))), 1, 3601)
	db.Close()
	lock.Close()

	b := open()
	defer func() { b.Close() }()
	if one(b.db, "SELECT id FROM invitations WHERE id=?", legacyID) == nil {
		t.Fatal("event migration lost existing source state")
	}
	call := func(p object, want int) object {
		t.Helper()
		code, raw := b.Dispatch(context.Background(), "owner/events", encode(p), nil)
		if code != want {
			t.Fatalf("event read %v: %d %s, want %d", p, code, raw, want)
		}
		return decode(raw)
	}
	items := func(page object) []any { return page["items"].([]any) }
	if got := call(object{}, 200); len(items(got)) != 0 || text(got, "cursor") != "" {
		t.Fatal("migration backfilled historical source records")
	}
	changed := b.EventChanges()
	inv := nested(b.issue(false, unix()), "invitation")
	select {
	case <-changed:
	default:
		t.Fatal("committed event did not wake subscribers")
	}
	first := call(object{}, 200)
	firstID := text(first, "cursor")
	if len(items(first)) != 1 || text(items(first)[0].(object), "type") != "connection.invitation_issued" || !eventCursor.MatchString(firstID) {
		t.Fatalf("unexpected first page: %v", first)
	}
	// An event emitted in a refused source transaction must not escape.
	changed = b.EventChanges()
	expectLifetimeRefusal(t, func() {
		b.tx(func(q *sql.Tx) object {
			exec(q, "UPDATE invitations SET state='revoked' WHERE id=?", inv["id"])
			reject()
			return nil
		})
	})
	select {
	case <-changed:
		t.Fatal("rolled back mutation woke subscribers")
	default:
	}
	if len(items(call(object{"after": firstID}, 200))) != 0 {
		t.Fatal("rolled back event became visible")
	}
	b.cancel(text(inv, "id"), unix())
	b.cancel(text(inv, "id"), unix())
	revoke := call(object{"after": firstID, "limit": 1}, 200)
	if len(items(revoke)) != 1 || revoke["has_more"] != false || text(items(revoke)[0].(object), "type") != "connection.invitation_revoked" {
		t.Fatalf("revocation retry emitted another event: %v", revoke)
	}
	revokeID := text(revoke, "cursor")
	b.Close()
	b = open()
	if got := call(object{"after": firstID}, 200); !same(got, revoke) {
		t.Fatal("replay changed after process restart")
	}
	call(object{"after": "not-a-cursor"}, 400)
	call(object{"after": "00000000000000000000000000000000"}, 409)
	call(object{"owner_id": b.owner}, 400)
	call(object{"limit": 51}, 400)

	// Retention is enforced in the same source transaction as the event.
	b.tx(func(q *sql.Tx) object {
		for i := 0; i < 4100; i++ {
			exec(q, "INSERT INTO invitations VALUES(?,?,?,?,?,'issued',NULL,NULL)", randomID(24), b.owner, hash([]byte(randomID(32))), 1, 3601)
		}
		return nil
	})
	if n := number(required(b.db, "SELECT count(*) AS n FROM owner_events"), "n"); n != 4096 {
		t.Fatalf("retained %d events, want 4096", n)
	}
	call(object{"after": revokeID}, 409)
	page := call(object{"limit": 50}, 200)
	if len(items(page)) != 50 || page["has_more"] != true {
		t.Fatal("wrong replay page")
	}
	next := call(object{"after": text(page, "cursor"), "limit": 50}, 200)
	if len(items(next)) != 50 || text(items(page)[49].(object), "cursor") == text(items(next)[0].(object), "cursor") {
		t.Fatal("cursor did not advance")
	}
}
