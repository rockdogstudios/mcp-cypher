package book

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"database/sql"
	"strconv"
)

func (b *Book) contact(q query, rid string, states ...string) object {
	c := required(q, "SELECT * FROM contacts WHERE id=? AND owner_id=?", rid, b.owner)
	if len(states) > 0 {
		ok := false
		for _, s := range states {
			if text(c, "status") == s {
				ok = true
			}
		}
		check(ok)
	}
	return c
}
func (b *Book) pinned(q query, rid string, der []byte, states ...string) object {
	c := b.contact(q, rid, states...)
	pin := required(q, "SELECT certificate FROM contact_certificates WHERE contact_id=?", rid)
	if !hmac.Equal(blob(pin, "certificate"), der) {
		deny()
	}
	verifyLeaf(object{"public_key": c["peer_public_key"], "endpoint": c["peer_endpoint"]}, der, unix())
	return c
}
func (b *Book) samePeer(c, i object) {
	check(text(c, "peer_id") == text(i, "id") && text(c, "peer_public_key") == text(i, "public_key") && number(c, "peer_key_version") == number(i, "key_version") && text(c, "peer_endpoint") == text(i, "endpoint"))
}
func (b *Book) pending(q query, rid string, peer, identity object, now int64) {
	check(text(peer, "id") != b.owner && one(q, "SELECT 1 FROM contacts WHERE owner_id=? AND peer_id=? AND status!='revoked'", b.owner, peer["id"]) == nil)
	exec(q, "INSERT INTO contacts(id,owner_id,peer_id,peer_endpoint,peer_public_key,peer_key_version,shared_name,shared_description,profile_editor_id,status,updated_at) VALUES(?,?,?,?,?,?,?,?,?,'pending',?)", rid, b.owner, peer["id"], peer["endpoint"], peer["public_key"], peer["key_version"], identity["name"], identity["description"], b.owner, now)
	exec(q, "INSERT INTO private_contact_labels VALUES(?,?)", rid, peer["name"])
}
func pin(q query, rid string, der []byte) {
	p := one(q, "SELECT certificate FROM contact_certificates WHERE contact_id=?", rid)
	check(p == nil || hmac.Equal(blob(p, "certificate"), der))
	exec(q, "INSERT OR IGNORE INTO contact_certificates VALUES(?,?)", rid, der)
}
func registration(q query, rid string) object {
	r := one(q, "SELECT event_envelope FROM contact_events WHERE contact_id=? AND event_type='registration'", rid)
	if r == nil {
		return nil
	}
	return decode(blob(r, "event_envelope"))
}
func saveRegistration(q query, m object, now int64) {
	rid := text(m, "id")
	exec(q, "INSERT INTO contact_events VALUES(?,?,'registration',?,1,?,?)", "registration:"+rid, rid, m["issuer_id"], now, encode(m))
}

// New invitations have one hour. Older signed five-minute invitations retain
// their original (shorter) deadline during a staged upgrade.
const invitationLifetime int64 = 3600
const legacyInvitationLifetime int64 = 300

func (b *Book) issue(reference bool, now int64) object {
	return b.tx(func(q *sql.Tx) object {
		i := b.identity(q)
		key, der := b.currentKey(i)
		defer clear(key)
		rid, token := randomID(24), randomID(32)
		inv := packet("invitation")
		inv["id"], inv["issuer"], inv["token"], inv["created_at"], inv["expires_at"] = rid, i, token, now, now+invitationLifetime
		p := b.signedOffer(i, key, der, inv)
		exec(q, "INSERT INTO invitations VALUES(?,?,?,?,?,'issued',NULL,NULL)", rid, b.owner, hash([]byte(token)), now, now+invitationLifetime)
		if reference {
			exec(q, "INSERT INTO invitation_references(invitation_id,offer_digest) VALUES(?,?)", rid, hash(encode(p)))
		}
		return p
	})
}
func (b *Book) redeem(token string, now int64) object {
	check(len(unb64(token, 43)) == 32)
	return b.tx(func(q *sql.Tx) object {
		i := b.identity(q)
		key, der := b.currentKey(i)
		defer clear(key)
		r := required(q, "SELECT i.id,i.created_at,i.expires_at,r.offer_digest FROM invitations i JOIN invitation_references r ON r.invitation_id=i.id WHERE i.token_digest=? AND i.issuer_id=? AND i.state='issued' AND i.created_at<=? AND i.expires_at>? AND r.redeemed_at IS NULL", hash([]byte(token)), b.owner, now, now)
		inv := packet("invitation")
		inv["id"], inv["issuer"], inv["token"], inv["created_at"], inv["expires_at"] = r["id"], i, token, r["created_at"], r["expires_at"]
		p := b.signedOffer(i, key, der, inv)
		check(hmac.Equal(blob(r, "offer_digest"), hash(encode(p))))
		check(exec(q, "UPDATE invitation_references SET redeemed_at=? WHERE invitation_id=? AND redeemed_at IS NULL", now, r["id"]) == 1)
		return p
	})
}
func (b *Book) claim(ctx context.Context, offer object, now int64) object {
	inv, peerDer := b.verifyOffer(offer, now)
	peer := nested(inv, "issuer")
	rid, token := text(inv, "id"), text(inv, "token")
	claim := b.tx(func(q *sql.Tx) object {
		i := b.identity(q)
		key, der := b.currentKey(i)
		defer clear(key)
		if c := one(q, "SELECT * FROM contacts WHERE id=?", rid); c != nil {
			check(text(c, "status") == "pending" || text(c, "status") == "active")
			b.samePeer(c, peer)
		} else {
			b.pending(q, rid, peer, i, now)
		}
		pin(q, rid, peerDer)
		exec(q, "INSERT OR IGNORE INTO received_introductions VALUES(?,?)", rid, inv["expires_at"])
		c := claims(i, der, rid, text(peer, "id"))
		c["token_sha256"] = hexhash([]byte(token))
		p := packet("enrollment_claim")
		p["relationship_id"], p["token"], p["identity"], p["certificate"], p["proof"] = rid, token, i, base(der), sign(key, c, "cypher-claim-v1")
		return p
	})
	reply := b.post(ctx, text(peer, "endpoint"), "claims", claim, false)
	check(same(reply, object{"relationship_id": rid, "state": "claimed"}))
	return reply
}
func (b *Book) receiveClaim(p object, now int64) object {
	b.validate(p, "enrollment_claim")
	peer := nested(p, "identity")
	der := unb64(text(p, "certificate"), 16384)
	key := verifyLeaf(peer, der, now)
	rid, token := text(p, "relationship_id"), text(p, "token")
	check(len(unb64(token, 43)) == 32)
	c := claims(peer, der, rid, b.owner)
	c["token_sha256"] = hexhash([]byte(token))
	proof(text(p, "proof"), key, c, "cypher-claim-v1")
	return b.tx(func(q *sql.Tx) object {
		i := required(q, "SELECT * FROM invitations WHERE id=? AND issuer_id=?", rid, b.owner)
		check(number(i, "created_at") <= now && now < number(i, "expires_at") && hmac.Equal(blob(i, "token_digest"), hash([]byte(token))))
		d := hash(encode(p))
		if text(i, "state") == "claimed" && text(i, "claimant_id") == text(peer, "id") {
			b.samePeer(b.contact(q, rid, "pending"), peer)
			pin(q, rid, der)
			prior := required(q, "SELECT digest FROM enrollment_claims WHERE contact_id=?", rid)
			check(hmac.Equal(blob(prior, "digest"), d))
		} else {
			check(text(i, "state") == "issued")
			b.pending(q, rid, peer, b.identity(q), now)
			pin(q, rid, der)
			exec(q, "INSERT INTO enrollment_claims VALUES(?,?,?)", rid, d, encode(peer))
			exec(q, "UPDATE invitations SET state='claimed',claimant_id=? WHERE id=?", peer["id"], rid)
		}
		return object{"relationship_id": rid, "state": "claimed"}
	})
}
func (b *Book) approve(rid string, claimant object, now int64) object {
	return b.tx(func(q *sql.Tx) object {
		saved := required(q, "SELECT claimant_identity FROM enrollment_claims WHERE contact_id=?", rid)
		check(same(decode(blob(saved, "claimant_identity")), claimant))
		c := b.contact(q, rid, "pending", "active")
		b.samePeer(c, claimant)
		i := required(q, "SELECT * FROM invitations WHERE id=?", rid)
		check(text(i, "claimant_id") == text(claimant, "id"))
		if text(i, "state") != "accepted" {
			check(text(i, "state") == "claimed" && number(i, "created_at") <= now && now < number(i, "expires_at"))
			exec(q, "UPDATE invitations SET state='accepted',accepted_at=? WHERE id=?", now, rid)
		}
		if prior := registration(q, rid); prior != nil {
			return prior
		}
		p := packet("relationship")
		p["id"], p["issuer_id"], p["claimant_id"], p["phase"], p["name"], p["description"] = rid, b.owner, claimant["id"], "register", c["shared_name"], c["shared_description"]
		b.validate(p, "relationship")
		saveRegistration(q, p, now)
		return p
	})
}
func (b *Book) register(ctx context.Context, rid string) object {
	c := b.contact(b.db, rid, "pending", "active")
	event := registration(b.db, rid)
	check(event != nil)
	var expected object
	if text(event, "issuer_id") == b.owner {
		expected = copyObject(event)
		expected["phase"] = "registered"
	} else {
		event["phase"] = "registered"
		expected = object{"relationship_id": rid, "state": "active"}
	}
	reply := b.post(ctx, text(c, "peer_endpoint"), "registrations", event, true)
	check(same(reply, expected))
	return reply
}
func (b *Book) receiveRegistration(p object, der []byte, now int64) object {
	b.validate(p, "relationship")
	rid := text(p, "id")
	registering := text(p, "phase") == "register"
	return b.tx(func(q *sql.Tx) object {
		c := b.pinned(q, rid, der, "pending", "active")
		if registering {
			check(text(p, "issuer_id") == text(c, "peer_id") && text(p, "claimant_id") == b.owner)
		} else {
			check(text(p, "issuer_id") == b.owner && text(p, "claimant_id") == text(c, "peer_id"))
		}
		old := registration(q, rid)
		original := copyObject(p)
		original["phase"] = "register"
		check(old == nil || same(old, original))
		if registering {
			check(one(q, "SELECT 1 FROM invitations WHERE id=?", rid) == nil)
		} else {
			check(old != nil && one(q, "SELECT 1 FROM invitations WHERE id=? AND state='accepted'", rid) != nil)
		}
		if text(c, "status") == "pending" {
			exec(q, "UPDATE contacts SET status='active',established_at=?,updated_at=?,shared_name=?,shared_description=?,profile_editor_id=? WHERE id=?", now, now, p["name"], p["description"], p["issuer_id"], rid)
			if registering {
				saveRegistration(q, original, now)
			}
		}
		if registering {
			reply := copyObject(p)
			reply["phase"] = "registered"
			return reply
		}
		return object{"relationship_id": rid, "state": "active"}
	})
}
func (b *Book) cancel(rid string, now int64) object {
	return b.tx(func(q *sql.Tx) object {
		i := one(q, "SELECT state FROM invitations WHERE id=? AND issuer_id=?", rid, b.owner)
		c := one(q, "SELECT status,established_at FROM contacts WHERE id=? AND owner_id=?", rid, b.owner)
		check((i != nil || c != nil) && (i == nil || text(i, "state") != "accepted"))
		if c != nil {
			check((text(c, "status") == "pending" || text(c, "status") == "revoked") && c["established_at"] == nil && registration(q, rid) == nil)
			exec(q, "UPDATE contacts SET status='revoked',updated_at=? WHERE id=?", now, rid)
		}
		if i != nil {
			exec(q, "UPDATE invitations SET state='revoked' WHERE id=?", rid)
			return object{"relationship_id": rid, "state": "cancelled"}
		}
		return object{"relationship_id": rid, "state": "abandoned"}
	})
}
func (b *Book) applyRotation(p object, now int64) object {
	b.validate(p, "key_rotation")
	rid := text(p, "relationship_id")
	i := nested(p, "identity")
	der := unb64(text(p, "certificate"), 16384)
	key := verifyLeaf(i, der, now)
	previous := text(p, "previous_key")
	version := number(p, "previous_version")
	check(version >= 1 && number(i, "key_version") == version+1 && text(i, "public_key") != previous)
	c := claims(i, der, rid, b.owner)
	c["previous_key"], c["previous_version"] = previous, version
	oldKey := unb64(previous, 43)
	check(len(oldKey) == 32)
	proof(text(p, "previous_proof"), ed25519.PublicKey(oldKey), c, "cypher-rotate-old-v1")
	proof(text(p, "next_proof"), key, c, "cypher-rotate-new-v1")
	return b.tx(func(q *sql.Tx) object {
		row := b.contact(q, rid, "active")
		check(text(row, "peer_id") == text(i, "id") && text(row, "peer_endpoint") == text(i, "endpoint"))
		eventID := "peer-key:" + rid + ":" + strconv.FormatInt(number(i, "key_version"), 10)
		if number(row, "peer_key_version") == number(i, "key_version") && text(row, "peer_public_key") == text(i, "public_key") {
			prior := required(q, "SELECT event_envelope FROM contact_events WHERE id=?", eventID)
			check(same(decode(blob(prior, "event_envelope")), p))
		} else {
			check(number(row, "peer_key_version") == version && text(row, "peer_public_key") == previous)
			exec(q, "UPDATE contacts SET peer_public_key=?,peer_key_version=?,updated_at=? WHERE id=?", i["public_key"], i["key_version"], now, rid)
			exec(q, "INSERT OR REPLACE INTO contact_certificates VALUES(?,?)", rid, der)
			exec(q, "INSERT INTO contact_events VALUES(?,?,'peer-key',?,?,?,?)", eventID, rid, i["id"], i["key_version"], now, encode(p))
		}
		return object{"relationship_id": rid, "key_version": i["key_version"]}
	})
}
func (b *Book) applyEndpoint(p object, der []byte, now int64) object {
	b.validate(p, "endpoint_migration")
	i := nested(p, "identity")
	rid := text(p, "relationship_id")
	epoch := number(p, "endpoint_epoch")
	canonical(text(p, "previous_endpoint"))
	check(text(i, "endpoint") != text(p, "previous_endpoint"))
	key := verifyLeaf(i, der, now)
	c := claims(i, der, rid, b.owner)
	c["previous_endpoint"], c["endpoint_epoch"] = p["previous_endpoint"], p["endpoint_epoch"]
	proof(text(p, "proof"), key, c, "cypher-endpoint-migration-v1")
	return b.tx(func(q *sql.Tx) object {
		row := b.pinned(q, rid, der, "active")
		check(text(row, "peer_id") == text(i, "id") && text(row, "peer_public_key") == text(i, "public_key") && number(row, "peer_key_version") == number(i, "key_version"))
		prev := one(q, "SELECT epoch,envelope FROM peer_endpoint_epoch WHERE contact_id=?", rid)
		if prev != nil && number(prev, "epoch") == epoch && same(decode(blob(prev, "envelope")), p) && text(row, "peer_endpoint") == text(i, "endpoint") {
			return object{"relationship_id": rid, "endpoint_epoch": epoch}
		}
		check((prev == nil || number(prev, "epoch") < epoch) && text(row, "peer_endpoint") == text(p, "previous_endpoint"))
		exec(q, "UPDATE contacts SET peer_endpoint=?,updated_at=? WHERE id=?", i["endpoint"], now, rid)
		exec(q, "INSERT OR REPLACE INTO peer_endpoint_epoch VALUES(?,?,?)", rid, epoch, encode(p))
		return object{"relationship_id": rid, "endpoint_epoch": epoch}
	})
}
func (b *Book) deliverNotice(ctx context.Context, rid string, version int64, endpoint bool, now int64) object {
	c := b.contact(b.db, rid, "active")
	table, key, route, field := "rotation_notices", "key_version", "rotations", "key_version"
	if endpoint {
		table, key, route, field = "endpoint_notices", "epoch", "endpoint-migrations", "endpoint_epoch"
	}
	row := required(b.db, "SELECT envelope FROM "+table+" WHERE contact_id=? AND "+key+"=?", rid, version)
	p := decode(blob(row, "envelope"))
	reply := b.post(ctx, text(c, "peer_endpoint"), route, p, endpoint)
	check(same(reply, object{"relationship_id": rid, field: version}))
	if endpoint {
		exec(b.db, "UPDATE endpoint_notices SET acknowledged_at=COALESCE(acknowledged_at,?) WHERE contact_id=? AND epoch=?", now, rid, version)
	}
	return reply
}
