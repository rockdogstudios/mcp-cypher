package book

import (
	"crypto/ed25519"
	"database/sql"
	"strings"
)

func readyForNotice(tx *sql.Tx) {
	check(one(tx, "SELECT 1 FROM contacts WHERE status='pending' LIMIT 1") == nil)
	check(one(tx, "SELECT 1 FROM endpoint_notices n JOIN contacts c ON c.id=n.contact_id WHERE c.status='active' AND n.acknowledged_at IS NULL LIMIT 1") == nil)
}

func (b *Book) rotate() object {
	return b.tx(func(tx *sql.Tx) object {
		readyForNotice(tx)
		old := b.identity(tx)
		previous, _ := b.readKey(number(old, "key_version"))
		defer clear(previous)
		check(base(previous.Public().(ed25519.PublicKey)) == text(old, "public_key"))
		version := number(old, "key_version") + 1
		next, der := b.readKey(version)
		defer clear(next)
		after := copyObject(old)
		after["public_key"] = base(next.Public().(ed25519.PublicKey))
		after["key_version"] = version
		check(after["public_key"] != old["public_key"])
		verifyLeaf(after, der, unix())
		b.validate(after, "identity")
		exec(tx, "UPDATE identity SET public_key=?,key_version=? WHERE id=?", after["public_key"], version, b.owner)
		exec(tx, "UPDATE invitations SET state='revoked' WHERE state='issued'")
		for _, peer := range rows(tx, "SELECT id,peer_id FROM contacts WHERE status='active'") {
			rid := text(peer, "id")
			c := claims(after, der, rid, text(peer, "peer_id"))
			c["previous_key"], c["previous_version"] = old["public_key"], old["key_version"]
			notice := packet("key_rotation")
			notice["identity"], notice["relationship_id"], notice["certificate"] = after, rid, base(der)
			notice["previous_key"], notice["previous_version"] = old["public_key"], old["key_version"]
			notice["previous_proof"] = sign(previous, c, "cypher-rotate-old-v1")
			notice["next_proof"] = sign(next, c, "cypher-rotate-new-v1")
			b.validate(notice, "key_rotation")
			exec(tx, "INSERT INTO rotation_notices VALUES(?,?,?)", rid, version, encode(notice))
		}
		return object{"owner": b.owner, "key_version": version}
	})
}

func (b *Book) move(endpoint string) object {
	u := canonical(endpoint)
	check(!u.ForceQuery && u.Port() != "0" && !strings.HasSuffix(endpoint, "/") && !strings.ContainsAny(endpoint, "#%"))
	return b.tx(func(tx *sql.Tx) object {
		readyForNotice(tx)
		after := b.identity(tx)
		key, der := b.currentKey(after)
		old := text(after, "endpoint")
		check(old != endpoint)
		after["endpoint"] = endpoint
		b.validate(after, "identity")
		epoch := number(required(tx, "SELECT COALESCE(MAX(epoch),0)+1 AS epoch FROM endpoint_epoch WHERE owner_id=?", b.owner), "epoch")
		check(epoch > 0 && epoch <= 2147483647)
		for _, peer := range rows(tx, "SELECT id,peer_id FROM contacts WHERE status='active'") {
			rid := text(peer, "id")
			n := packet("endpoint_migration")
			n["identity"], n["relationship_id"], n["previous_endpoint"], n["endpoint_epoch"] = after, rid, old, epoch
			c := claims(after, der, rid, text(peer, "peer_id"))
			c["previous_endpoint"], c["endpoint_epoch"] = old, epoch
			n["proof"] = sign(key, c, "cypher-endpoint-migration-v1")
			b.validate(n, "endpoint_migration")
			exec(tx, "INSERT INTO endpoint_notices VALUES(?,?,?,NULL)", rid, epoch, encode(n))
		}
		exec(tx, "INSERT OR REPLACE INTO endpoint_epoch VALUES(?,?)", b.owner, epoch)
		exec(tx, "UPDATE identity SET endpoint=? WHERE id=?", endpoint, b.owner)
		exec(tx, "UPDATE invitations SET state='revoked' WHERE state='issued'")
		return object{"identity": after, "endpoint_epoch": epoch}
	})
}
