package book

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"encoding/base64"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

func fields(p object, keys ...string) {
	check(len(p) == len(keys))
	for _, k := range keys {
		_, ok := p[k]
		check(ok)
	}
}
func subset(p object, keys ...string) {
	allowed := map[string]bool{}
	for _, k := range keys {
		allowed[k] = true
	}
	for k := range p {
		check(allowed[k])
	}
}
func str(p object, k string, n int) string {
	v, ok := p[k]
	if !ok {
		return ""
	}
	s, ok := v.(string)
	check(ok && utf8.RuneCountInString(s) <= n)
	return s
}
func isOne(s string, values ...string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}
func page(p object) (int, string) {
	limit := int64(20)
	if _, ok := p["limit"]; ok {
		limit = number(p, "limit")
	}
	check(limit >= 1 && limit <= 50)
	return int(limit), str(p, "after", 128)
}
func cursor(s string) int64 {
	if s == "" {
		return 0
	}
	check(len(s) <= 19)
	for _, r := range s {
		check(r >= '0' && r <= '9')
	}
	v, e := strconv.ParseInt(s, 10, 64)
	check(e == nil && v >= 0)
	return v
}
func paged(items []object, limit int) object {
	var next any
	if len(items) > limit {
		items = items[:limit]
		next = items[len(items)-1]["id"]
	}
	return object{"items": items, "next": next}
}
func (b *Book) contacts(p object) object {
	subset(p, "limit", "after", "q", "status")
	limit, after := page(p)
	q, status := str(p, "q", 256), str(p, "status", 256)
	check(isOne(status, "", "pending", "active", "blocked", "revoked"))
	r := rows(b.db, `SELECT c.id,peer_id,shared_name,shared_description,status,profile_revision,COALESCE(l.label,'') AS label
 FROM contacts c LEFT JOIN private_contact_labels l ON l.contact_id=c.id WHERE owner_id=? AND c.id>? AND (?='' OR status=?)
 AND (?='' OR instr(fold(COALESCE(l.label,'')),fold(?)) OR instr(fold(shared_name),fold(?)) OR instr(fold(shared_description),fold(?)))
 ORDER BY c.id LIMIT ?`, b.owner, after, status, status, q, q, q, q, limit+1)
	return paged(r, limit)
}
func (b *Book) invitations(p object, now int64) object {
	subset(p, "limit", "after")
	limit, after := page(p)
	r := rows(b.db, `SELECT i.id,'issued' AS direction,i.expires_at,CASE WHEN c.status='active' THEN 'active' WHEN c.status='blocked' THEN 'blocked'
 WHEN i.state='accepted' THEN 'registration_pending' WHEN i.state='revoked' THEN 'cancelled' WHEN i.expires_at<=? THEN 'expired' ELSE i.state END AS stage,
 c.peer_id,l.label FROM invitations i LEFT JOIN contacts c ON c.id=i.id LEFT JOIN private_contact_labels l ON l.contact_id=c.id WHERE i.issuer_id=? AND i.id>?
 UNION ALL SELECT c.id,'received',r.expires_at,CASE WHEN c.status='revoked' THEN 'abandoned' WHEN c.status='pending' THEN 'awaiting_issuer' ELSE c.status END,c.peer_id,l.label
 FROM contacts c LEFT JOIN received_introductions r ON r.contact_id=c.id LEFT JOIN private_contact_labels l ON l.contact_id=c.id
 LEFT JOIN invitations i ON i.id=c.id WHERE c.owner_id=? AND c.id>? AND i.id IS NULL ORDER BY 1 LIMIT ?`, now, b.owner, after, b.owner, after, limit+1)
	return paged(r, limit)
}
func (b *Book) messages(p object, inbox bool) object {
	limit, after := page(p)
	idx := cursor(after)
	var r []object
	if inbox {
		subset(p, "limit", "after")
		r = rows(b.db, `SELECT a.sequence,m.envelope,m.read_at FROM inbox_arrivals a JOIN messages m ON m.id=a.message_id WHERE a.sequence>? ORDER BY a.sequence LIMIT ?`, idx, limit+1)
	} else {
		subset(p, "limit", "after", "relationship_id", "direction", "q", "read_state", "archive_state", "delivery_state")
		rid, direction, q, read, archive, delivery := str(p, "relationship_id", 256), str(p, "direction", 256), str(p, "q", 256), str(p, "read_state", 256), str(p, "archive_state", 256), str(p, "delivery_state", 256)
		check(isOne(direction, "", "inbound", "outbound") && isOne(read, "", "read", "unread") && isOne(archive, "", "active", "archived", "all") && isOne(delivery, "", "queued", "acknowledged", "cancelled", "failed", "sent"))
		if rid != "" {
			b.contact(b.db, rid)
		}
		where := []string{"a.sequence>?", "c.owner_id=?"}
		args := []any{idx, b.owner}
		for _, f := range []struct{ col, val string }{{"m.contact_id", rid}, {"m.direction", direction}, {"o.state", delivery}} {
			if f.val != "" {
				where = append(where, f.col+"=?")
				args = append(args, f.val)
			}
		}
		if read != "" {
			where = append(where, "m.direction='inbound'")
			if read == "read" {
				where = append(where, "m.read_at IS NOT NULL")
			} else {
				where = append(where, "m.read_at IS NULL")
			}
		}
		if archive != "all" {
			if archive == "archived" {
				where = append(where, "ar.archived_at IS NOT NULL")
			} else {
				where = append(where, "ar.archived_at IS NULL")
			}
		}
		if q != "" {
			where = append(where, "(instr(fold(COALESCE(json_extract(CAST(m.envelope AS TEXT),'$.body'),'')),fold(?)) OR instr(fold(COALESCE(json_extract(CAST(m.envelope AS TEXT),'$.reference.label'),'')),fold(?)))")
			args = append(args, q, q)
		}
		args = append(args, limit+1)
		r = rows(b.db, `SELECT a.sequence,m.envelope,m.direction,m.read_at,m.received_at,o.state AS delivery_state,ar.archived_at FROM message_arrivals a JOIN messages m ON m.id=a.message_id
  JOIN contacts c ON c.id=m.contact_id LEFT JOIN outbox o ON o.message_id=m.id LEFT JOIN message_archive ar ON ar.message_id=m.id
  WHERE `+strings.Join(where, " AND ")+" ORDER BY a.sequence LIMIT ?", args...)
	}
	items := []object{}
	var last any
	size := 0
	cap := 850000
	if inbox {
		cap = 900000
	}
	for _, row := range r {
		raw := blob(row, "envelope")
		if len(items) > 0 && (len(items) == limit || size+len(raw) > cap) {
			return object{"items": items, "next": last}
		}
		last = strconv.FormatInt(number(row, "sequence"), 10)
		delete(row, "sequence")
		delete(row, "envelope")
		row["message"] = decode(raw)
		items = append(items, row)
		size += len(raw) + 200
	}
	return object{"items": items, "next": nil}
}
func (b *Book) state(id, action string, now int64) object {
	return b.tx(func(q *sql.Tx) object {
		r := required(q, "SELECT m.direction FROM messages m JOIN contacts c ON c.id=m.contact_id WHERE m.id=? AND c.owner_id=?", id, b.owner)
		switch action {
		case "read", "unread":
			check(text(r, "direction") == "inbound")
			if action == "read" {
				exec(q, "UPDATE messages SET read_at=COALESCE(read_at,?) WHERE id=?", now, id)
			} else {
				exec(q, "UPDATE messages SET read_at=NULL WHERE id=?", id)
			}
		case "archive":
			exec(q, "INSERT OR IGNORE INTO message_archive VALUES(?,?)", id, now)
		case "unarchive":
			exec(q, "DELETE FROM message_archive WHERE message_id=?", id)
		default:
			reject()
		}
		return object{"message_id": id, "action": action}
	})
}
func storeMessage(q query, m object, direction string, received any) {
	exec(q, "INSERT INTO messages(id,contact_id,sender_id,recipient_id,direction,envelope,protocol_version,created_at,received_at) VALUES(?,?,?,?,?,?,1,?,?)", m["id"], m["relationship_id"], m["sender_id"], m["recipient_id"], direction, encode(m), m["created_at"], received)
}
func (b *Book) send(rid, body string, now int64, resource object) object {
	return b.tx(func(q *sql.Tx) object {
		c := b.contact(q, rid, "active")
		kind := "message"
		if resource != nil {
			kind = "reference_message"
		}
		m := packet(kind)
		m["id"], m["relationship_id"], m["sender_id"], m["recipient_id"], m["created_at"], m["body"] = randomID(24), rid, b.owner, c["peer_id"], now, body
		if resource != nil {
			m["reference"] = descriptor(resource, randomID(24))
		}
		b.validate(m, kind)
		storeMessage(q, m, "outbound", nil)
		exec(q, "INSERT INTO outbox(message_id,state) VALUES(?,'queued')", m["id"])
		if resource != nil {
			ref := nested(m, "reference")
			exec(q, "INSERT INTO reference_grants VALUES(?,?,?,NULL)", ref["id"], m["id"], resource["id"])
		}
		return m
	})
}
func (b *Book) receiveMessage(m object, der []byte, now int64, kind string) object {
	b.validate(m, kind)
	rid := text(m, "relationship_id")
	return b.tx(func(q *sql.Tx) object {
		c := b.pinned(q, rid, der, "active")
		check(text(m, "sender_id") == text(c, "peer_id") && text(m, "recipient_id") == b.owner)
		old := one(q, "SELECT envelope FROM messages WHERE id=?", m["id"])
		if old != nil && !same(decode(blob(old, "envelope")), m) {
			panic(failure{409})
		}
		if old == nil {
			storeMessage(q, m, "inbound", now)
		}
		ack := packet("ack")
		ack["status"], ack["message_id"], ack["relationship_id"], ack["sender_id"], ack["recipient_id"] = "received", m["id"], rid, b.owner, c["peer_id"]
		return ack
	})
}
func (b *Book) deliver(ctx context.Context, id string) object {
	r := required(b.db, "SELECT m.envelope,o.state FROM messages m JOIN outbox o ON o.message_id=m.id WHERE m.id=? AND m.direction='outbound'", id)
	check(isOne(text(r, "state"), "queued", "acknowledged"))
	if text(r, "state") == "queued" {
		m := decode(blob(r, "envelope"))
		rid := text(m, "relationship_id")
		c := b.contact(b.db, rid, "active")
		route := "messages"
		if text(m, "type") == "reference_message" {
			route = "reference-messages"
		}
		ack := b.post(ctx, text(c, "peer_endpoint"), route, m, true)
		b.validate(ack, "ack")
		check(text(ack, "message_id") == id && text(ack, "relationship_id") == rid && text(ack, "sender_id") == text(c, "peer_id") && text(ack, "recipient_id") == b.owner)
		b.tx(func(q *sql.Tx) object {
			b.contact(q, rid, "active")
			check(exec(q, "UPDATE outbox SET state='acknowledged' WHERE message_id IN(SELECT id FROM messages WHERE id=? AND contact_id=? AND direction='outbound')", id, rid) != 0)
			return nil
		})
	}
	return object{"message_id": id, "state": "acknowledged"}
}
func (b *Book) profile(p object, der []byte, now int64, owner bool) object {
	b.validate(p, "profile_change")
	rid := text(p, "relationship_id")
	return b.tx(func(q *sql.Tx) object {
		var c object
		if owner {
			c = b.contact(q, rid, "active")
		} else {
			c = b.pinned(q, rid, der, "active")
		}
		reg := registration(q, rid)
		check(reg != nil)
		issuer, actor := text(reg, "issuer_id"), text(p, "actor_id")
		if owner {
			check(issuer == b.owner)
		}
		if issuer == b.owner {
			expected := text(c, "peer_id")
			if owner {
				expected = b.owner
			}
			check(actor == expected)
		} else {
			check(issuer == text(c, "peer_id") && isOne(actor, b.owner, text(c, "peer_id")))
		}
		eventID := "profile:" + text(p, "id")
		old := one(q, "SELECT event_envelope FROM contact_events WHERE id=?", eventID)
		if old != nil {
			check(same(decode(blob(old, "event_envelope")), p))
			return p
		}
		check(number(c, "profile_revision") == number(p, "base_revision"))
		revision := number(p, "base_revision") + 1
		exec(q, "UPDATE contacts SET shared_name=?,shared_description=?,profile_revision=?,profile_editor_id=?,updated_at=? WHERE id=?", p["name"], p["description"], revision, actor, now, rid)
		exec(q, "INSERT INTO contact_events VALUES(?,?,'profile',?,?,?,?)", eventID, rid, actor, revision, now, encode(p))
		return p
	})
}
func (b *Book) ownerProfile(ctx context.Context, p object, now int64) object {
	rid := text(p, "relationship_id")
	c := b.contact(b.db, rid, "active")
	m := copyObject(p)
	m["version"], m["type"], m["actor_id"] = 1, "profile_change", b.owner
	b.validate(m, "profile_change")
	reg := registration(b.db, rid)
	check(reg != nil)
	issuer := text(reg, "issuer_id") == b.owner
	if issuer {
		b.profile(m, nil, now, true)
	}
	result := b.post(ctx, text(c, "peer_endpoint"), "profiles", m, true)
	check(same(result, m))
	if !issuer {
		der := blob(required(b.db, "SELECT certificate FROM contact_certificates WHERE contact_id=?", rid), "certificate")
		b.profile(result, der, now, false)
	}
	return result
}

const maxResource = 524288

var filenamePattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$")
var mediaPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9.+-]{0,63}/[A-Za-z0-9][A-Za-z0-9.+-]{0,63}$")

func (b *Book) resourceBytes(name string) []byte {
	check(b.resourceDir != "" && filenamePattern.MatchString(name))
	fd, e := syscall.Open(b.resourceDir, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if e != nil {
		deny()
	}
	defer syscall.Close(fd)
	var st syscall.Stat_t
	check(syscall.Fstat(fd, &st) == nil && st.Uid == uint32(os.Geteuid()) && st.Mode&0077 == 0)
	child, e := syscall.Openat(fd, name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if e != nil {
		deny()
	}
	f := os.NewFile(uintptr(child), "private-resource")
	defer f.Close()
	check(syscall.Fstat(child, &st) == nil && st.Mode&syscall.S_IFMT == syscall.S_IFREG && st.Uid == uint32(os.Geteuid()) && st.Mode&0077 == 0 && st.Nlink == 1 && st.Size > 0 && st.Size <= maxResource)
	raw, e := io.ReadAll(io.LimitReader(f, maxResource+1))
	check(e == nil && len(raw) > 0 && len(raw) <= maxResource)
	return raw
}
func descriptor(row object, id string) object {
	if id == "" {
		id = text(row, "id")
	}
	return object{"id": id, "label": row["label"], "media_type": row["media_type"], "size": row["size"], "sha256": row["sha256"]}
}
func (b *Book) addResource(p object) object {
	fields(p, "filename", "label", "media_type")
	name, label, media := str(p, "filename", 128), str(p, "label", 200), str(p, "media_type", 129)
	check(strings.TrimSpace(label) != "" && mediaPattern.MatchString(media))
	raw := b.resourceBytes(name)
	id := randomID(24)
	exec(b.db, "INSERT INTO resource_catalog VALUES(?,?,?,?,?,?)", id, name, label, media, len(raw), hexhash(raw))
	return descriptor(required(b.db, "SELECT * FROM resource_catalog WHERE id=?", id), "")
}
func (b *Book) resources(p object) object {
	subset(p, "limit", "after")
	l, a := page(p)
	r := rows(b.db, "SELECT * FROM resource_catalog WHERE id>? ORDER BY id LIMIT ?", a, l+1)
	for i, v := range r {
		r[i] = descriptor(v, "")
	}
	return paged(r, l)
}
func (b *Book) share(ctx context.Context, p object, now int64) object {
	fields(p, "relationship_id", "resource_id", "body")
	rid := text(p, "relationship_id")
	c := b.contact(b.db, rid, "active")
	r := required(b.db, "SELECT * FROM resource_catalog WHERE id=?", p["resource_id"])
	cap := packet("reference_capability")
	cap["relationship_id"] = rid
	reply := b.post(ctx, text(c, "peer_endpoint"), "reference-capability", cap, true)
	check(same(reply, object{"profile": "cypher-references/1"}))
	return b.send(rid, str(p, "body", 65536), now, r)
}
func (b *Book) referenceContent(p object, der []byte, now int64) object {
	b.validate(p, "reference_request")
	rid := text(p, "relationship_id")
	return b.tx(func(q *sql.Tx) object {
		c := b.pinned(q, rid, der, "active")
		r := one(q, `SELECT r.*,g.id AS grant_id FROM reference_grants g JOIN resource_catalog r ON r.id=g.resource_id JOIN messages m ON m.id=g.message_id
   WHERE g.id=? AND m.id=? AND m.contact_id=? AND m.direction='outbound' AND m.recipient_id=? AND g.revoked_at IS NULL`, p["reference_id"], p["message_id"], rid, c["peer_id"])
		if r == nil {
			deny()
		}
		raw := b.resourceBytes(text(r, "filename"))
		check(int64(len(raw)) == number(r, "size") && hmac.Equal([]byte(hexhash(raw)), []byte(text(r, "sha256"))))
		m := packet("reference_content")
		m["reference"], m["content"] = descriptor(r, text(r, "grant_id")), base64.RawURLEncoding.EncodeToString(raw)
		return m
	})
}
func (b *Book) openReference(ctx context.Context, id string) object {
	r := required(b.db, "SELECT envelope FROM messages WHERE id=? AND direction='inbound'", id)
	m := decode(blob(r, "envelope"))
	b.validate(m, "reference_message")
	rid := text(m, "relationship_id")
	c := b.contact(b.db, rid, "active")
	p := packet("reference_request")
	p["relationship_id"], p["message_id"], p["reference_id"] = rid, id, nested(m, "reference")["id"]
	resp := b.post(ctx, text(c, "peer_endpoint"), "reference-content", p, true)
	b.validate(resp, "reference_content")
	raw := unb64(text(resp, "content"), 699056)
	ref := nested(m, "reference")
	check(same(resp["reference"], ref) && int64(len(raw)) == number(ref, "size") && hexhash(raw) == text(ref, "sha256"))
	return resp
}
