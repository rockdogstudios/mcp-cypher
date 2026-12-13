package book

import (
	"context"
	"database/sql"
	"strings"
)

// Dispatch is called only by the authenticated gateway. No public socket or
// separate backend service is needed. Peer routes use independently pinned TLS
// proof; owner scope checks are performed by the gateway before dispatch.
func (b *Book) Dispatch(ctx context.Context, route string, raw, leaf []byte) (status int, reply []byte) {
	defer func() {
		if v := recover(); v != nil {
			status = 503
			if f, ok := v.(failure); ok {
				status = f.code
			}
			reply = []byte(`{"error":"local operation refused"}`)
			if route == "owner/events" && status == 409 {
				reply = []byte(`{"error":"event cursor unavailable"}`)
			}
		}
	}()
	if len(raw) == 0 || len(raw) > 1<<20 {
		reject()
	}
	select {
	case b.capacity <- struct{}{}:
		defer func() { <-b.capacity }()
	case <-ctx.Done():
		unavailable()
	}
	data := decode(raw)
	now := unix()
	var result object
	if owner, ok := strings.CutPrefix(route, "owner/"); ok {
		if owner == "events" {
			result = b.eventPage(ctx, data)
		} else {
			result = b.ownerCall(ctx, owner, data, now)
		}
	} else {
		switch route {
		case "invite":
			fields(data, "token")
			result = b.redeem(str(data, "token", 43), now)
		case "claims":
			result = b.receiveClaim(data, now)
		case "registrations":
			result = b.receiveRegistration(data, leaf, now)
		case "rotations":
			result = b.applyRotation(data, now)
		case "endpoint-migrations":
			result = b.applyEndpoint(data, leaf, now)
		case "profiles":
			result = b.profile(data, leaf, now, false)
		case "messages":
			result = b.receiveMessage(data, leaf, now, "message")
		case "reference-messages":
			result = b.receiveMessage(data, leaf, now, "reference_message")
		case "reference-capability":
			b.validate(data, "reference_capability")
			b.pinned(b.db, text(data, "relationship_id"), leaf, "active")
			result = object{"profile": "cypher-references/1"}
		case "reference-content":
			result = b.referenceContent(data, leaf, now)
		default:
			reject()
		}
	}
	reply = encode(result)
	if len(reply) > 1<<20 {
		unavailable()
	}
	return 200, reply
}

func (b *Book) ownerCall(ctx context.Context, op string, p object, now int64) object {
	switch op {
	case "identity":
		fields(p)
		return b.identity(b.db)
	case "offer":
		fields(p)
		return b.issue(false, now)
	case "offer-reference":
		fields(p)
		return b.issue(true, now)
	case "preview-offer":
		fields(p, "offer")
		offer := nested(p, "offer")
		b.verifyOffer(offer, now)
		return object{"state": "review_required", "offer": offer}
	case "preview-reference":
		fields(p, "reference")
		return b.previewReference(ctx, str(p, "reference", 384), now)
	case "claim":
		fields(p, "offer")
		return b.claim(ctx, nested(p, "offer"), now)
	case "claimant":
		fields(p, "relationship_id")
		r := required(b.db, "SELECT claimant_identity FROM enrollment_claims JOIN invitations ON invitations.id=enrollment_claims.contact_id WHERE invitations.id=? AND state='claimed' AND expires_at>?", p["relationship_id"], now)
		return decode(blob(r, "claimant_identity"))
	case "approve":
		fields(p, "relationship_id", "claimant")
		return b.approve(str(p, "relationship_id", 128), nested(p, "claimant"), now)
	case "register":
		fields(p, "relationship_id")
		return b.register(ctx, str(p, "relationship_id", 128))
	case "contacts":
		return b.contacts(p)
	case "invitations":
		return b.invitations(p, now)
	case "cancel-invitation":
		fields(p, "relationship_id")
		return b.cancel(str(p, "relationship_id", 128), now)
	case "contact-label":
		fields(p, "relationship_id", "label")
		rid, label := str(p, "relationship_id", 128), str(p, "label", 200)
		return b.tx(func(q *sql.Tx) object {
			b.contact(q, rid)
			// Legacy contacts may not yet have a label row. Seed an empty
			// label before updating so only a changed label emits an event.
			exec(q, "INSERT OR IGNORE INTO private_contact_labels VALUES(?,'')", rid)
			exec(q, "UPDATE private_contact_labels SET label=? WHERE contact_id=?", label, rid)
			return object{"relationship_id": rid, "label": label}
		})
	case "messages":
		return b.messages(p, false)
	case "inbox":
		return b.messages(p, true)
	case "message-state":
		fields(p, "message_id", "action")
		return b.state(str(p, "message_id", 128), str(p, "action", 12), now)
	case "read":
		fields(p, "message_id")
		id := str(p, "message_id", 128)
		return b.tx(func(q *sql.Tx) object {
			r := required(q, "UPDATE messages SET read_at=COALESCE(read_at,?) WHERE id=? AND direction='inbound' RETURNING read_at", now, id)
			return object{"message_id": id, "read_at": r["read_at"]}
		})
	case "send":
		fields(p, "relationship_id", "body")
		return b.send(str(p, "relationship_id", 128), str(p, "body", 65536), now, nil)
	case "deliver":
		fields(p, "message_id")
		return b.deliver(ctx, str(p, "message_id", 128))
	case "note":
		fields(p, "relationship_id", "text")
		rid := str(p, "relationship_id", 128)
		b.contact(b.db, rid)
		exec(b.db, "INSERT OR REPLACE INTO contact_notes VALUES(?,?,?)", rid, str(p, "text", 900000), now)
		return object{"state": "saved"}
	case "read-note":
		fields(p, "relationship_id")
		rid := str(p, "relationship_id", 128)
		b.contact(b.db, rid)
		r := one(b.db, "SELECT private_note FROM contact_notes WHERE contact_id=?", rid)
		note := ""
		if r != nil {
			note = text(r, "private_note")
		}
		return object{"relationship_id": rid, "text": note}
	case "block":
		fields(p, "relationship_id")
		rid := str(p, "relationship_id", 128)
		return b.tx(func(q *sql.Tx) object {
			b.contact(q, rid)
			exec(q, "UPDATE contacts SET status='blocked' WHERE id=?", rid)
			exec(q, "UPDATE outbox SET state='cancelled' WHERE state='queued' AND message_id IN(SELECT id FROM messages WHERE contact_id=?)", rid)
			return object{"state": "blocked"}
		})
	case "profile":
		fields(p, "relationship_id", "id", "base_revision", "name", "description")
		return b.ownerProfile(ctx, p, now)
	case "deliver-rotation":
		fields(p, "relationship_id", "key_version")
		return b.deliverNotice(ctx, str(p, "relationship_id", 128), number(p, "key_version"), false, now)
	case "deliver-endpoint":
		fields(p, "relationship_id", "endpoint_epoch")
		return b.deliverNotice(ctx, str(p, "relationship_id", 128), number(p, "endpoint_epoch"), true, now)
	case "resources":
		return b.resources(p)
	case "resource-add":
		return b.addResource(p)
	case "share-reference":
		return b.share(ctx, p, now)
	case "open-reference":
		fields(p, "message_id")
		return b.openReference(ctx, str(p, "message_id", 128))
	case "revoke-reference":
		fields(p, "reference_id")
		rid := str(p, "reference_id", 128)
		return b.tx(func(q *sql.Tx) object {
			check(exec(q, "UPDATE reference_grants SET revoked_at=COALESCE(revoked_at,?) WHERE id=?", now, rid) != 0)
			return object{"reference_id": rid, "state": "revoked"}
		})
	default:
		reject()
		return nil
	}
}
