"""Private SQLite handler for the Go TLS gateway. Run under a dedicated service UID."""
import argparse
import base64
import hashlib
import hmac
import json
import os
import signal
import socketserver
import sqlite3
import stat
import threading
import time
from http.server import BaseHTTPRequestHandler
from pathlib import Path

import jwt
from cryptography import x509
from cryptography.exceptions import InvalidSignature, UnsupportedAlgorithm
from cryptography.hazmat.primitives import serialization
from jsonschema import ValidationError

from key_lifecycle import (apply_rotation, enroll_claim, key_id, offer, request_enrollment,
                           unb64, offer_reference, redeem_reference)
from outgoing import post_peer, resolve_invitation_reference
from reference import unique_keys, Installation, MessageConflict, encode, validate
import blackbook as book
import storage
import endpoint
from key_lifecycle import verify_offer


def credential(directory, name):
    flags = os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC
    parent = os.open(directory, flags | os.O_DIRECTORY)
    try:
        st = os.fstat(parent)
        if st.st_uid not in (0, os.geteuid()) or st.st_mode & 0o077:
            raise PermissionError("private credential directory required")
        with os.fdopen(os.open(name, flags | os.O_NONBLOCK, dir_fd=parent), "rb") as f:
            st = os.fstat(f.fileno())
            if (not stat.S_ISREG(st.st_mode) or st.st_nlink != 1 or st.st_uid not in (0, os.geteuid())
                    or st.st_mode & 0o077 or not 0 < st.st_size <= 65536):
                raise PermissionError("private credential file required")
            return f.read(65537)
    finally:
        os.close(parent)


def open_installation(path, owner_id, directory):
    require_private_directory(path.parent)
    db = storage.connect(path, credential(directory, storage.KEY_NAME))
    try:
        rows = db.execute("SELECT * FROM identity").fetchall()
        if len(rows) != 1 or rows[0]["id"] != owner_id:
            raise ValueError("local owner mismatch")
        identity = dict(rows[0], type="identity", version=1)
        return Installation(path, identity, connection=db)
    except BaseException:
        db.close()
        raise


def identity_credentials(store, directory):
    prefix = "identity-" + str(store.identity["key_version"])
    return credential(directory, prefix + ".key"), credential(directory, prefix + ".der")


def deliver_message(store, message_id, directory):
    row = store.db.execute("""SELECT m.envelope,o.state FROM messages m JOIN outbox o ON o.message_id=m.id
                              WHERE m.id=? AND m.direction='outbound'""", (message_id,)).fetchone()
    if row is None or row["state"] not in ("queued", "acknowledged"):
        raise ValueError("unknown or cancelled outgoing message")
    if row["state"] == "queued":
        message = json.loads(row["envelope"])
        peer = contact(store, message["relationship_id"])
        store._contact(message["relationship_id"], peer, ("active",))
        ack = post_peer(peer["endpoint"], "reference-messages" if message["type"]=="reference_message" else "messages", message, identity_credentials(store, directory))
        validate(ack, "ack")
        if (ack["message_id"], ack["relationship_id"]) != (message_id, message["relationship_id"]):
            raise ValueError("misdirected delivery receipt")
        store.acknowledge(ack, peer)
    return {"message_id":message_id,"state":"acknowledged"}


def owner_page(store, operation, arguments):
    if set(arguments) - {"after", "limit"}:
        raise ValueError("unknown paging argument")
    limit = arguments.get("limit", 20)
    after = arguments.get("after", "")
    if type(limit) is not int or not 1 <= limit <= 50 or not isinstance(after, str):
        raise ValueError("invalid page")
    if operation == "contacts":
        rows = store.db.execute("""SELECT id,peer_id,shared_name,shared_description,status,profile_revision
                                   FROM contacts WHERE owner_id=? AND id>? ORDER BY id LIMIT ?""",
                                (store.id, after, limit+1)).fetchall()
        page = [dict(row) for row in rows[:limit]]
        return {"items":page, "next":page[-1]["id"] if len(rows)>limit else None}
    if after and (not after.isascii() or not after.isdecimal() or len(after)>19 or int(after)>2**63-1):
        raise ValueError("invalid inbox cursor")
    rows = store.db.execute("""SELECT a.sequence,m.envelope,m.read_at FROM inbox_arrivals a
                               JOIN messages m ON m.id=a.message_id WHERE a.sequence>?
                               ORDER BY a.sequence LIMIT ?""", (int(after or "0"), limit+1))
    items, size, last = [], 0, None
    for row in rows:
        # Keep large Unicode messages individually deliverable within the local HTTP limit.
        if items and (len(items)==limit or size + len(row["envelope"]) > 900000):
            return {"items":items, "next":last}
        items.append({"message":json.loads(row["envelope"]), "read_at":row["read_at"]})
        size += len(row["envelope"]) + 64
        last = str(row["sequence"])
    return {"items":items, "next":None}


def owner_operation(store, op, data, creds, now):
    if op == "preview-offer" and set(data) == {"offer"}:
        verify_offer(data["offer"], now)
        return {"state": "review_required", "offer": data["offer"]}
    if op == "preview-reference" and set(data) == {"reference"}:
        endpoint, token, packet = resolve_invitation_reference(data["reference"],store.identity["endpoint"])
        invite, _ = verify_offer(packet, now)
        if invite["issuer"]["endpoint"].rstrip("/") != endpoint or not hmac.compare_digest(invite["token"],token):
            raise ValueError("invitation reference does not match signed issuer")
        return {"state":"review_required","offer":packet}
    if op == "offer-reference" and not data:
        pem, leaf = identity_credentials(store, creds)
        key = serialization.load_pem_private_key(pem,password=None)
        return offer_reference(store,key,leaf,now)
    if op == "contacts": return book.contacts(store,data)
    if op == "inbox": return owner_page(store,op,data)
    if op == "invitations": return book.invitations(store,data,now)
    if op == "messages": return book.messages(store,data)
    if op == "resources": return book.resources(store,data)
    if op == "contact-label" and set(data)=={"relationship_id","label"}:
        rid=data["relationship_id"]; book.known_contact(store,rid); label=book.text_arg(data,"label",200)
        with store.db: store.db.execute("INSERT OR REPLACE INTO private_contact_labels VALUES (?,?)",(rid,label))
        return {"relationship_id":rid,"label":label}
    if op == "cancel-invitation" and set(data)=={"relationship_id"}:
        return book.cancel_invitation(store,data["relationship_id"],now)
    if op == "message-state" and set(data)=={"message_id","action"}:
        return book.message_state(store,data["message_id"],data["action"],now)
    if op == "resource-add" and set(data)=={"filename","label","media_type"}:
        return book.resource_add(store,data)
    if op == "revoke-reference" and set(data)=={"reference_id"}:
        return book.revoke_reference(store,data["reference_id"],now)
    if op == "share-reference" and set(data)=={"relationship_id","resource_id","body"}:
        rid=data["relationship_id"]; peer=contact(store,rid); store._contact(rid,peer,("active",))
        packet={"version":1,"type":"reference_capability","relationship_id":rid}
        response=post_peer(peer["endpoint"],"reference-capability",packet,identity_credentials(store,creds))
        if response!={"profile":book.PROFILE}: raise ValueError("peer does not support references")
        return book.share(store,rid,data["resource_id"],data["body"],now)
    if op == "open-reference" and set(data)=={"message_id"}:
        row=store.db.execute("SELECT envelope FROM messages WHERE id=? AND direction='inbound'",(data["message_id"],)).fetchone()
        if not row:raise ValueError("unknown received reference")
        m=json.loads(row[0]); validate(m,"reference_message"); rid=m["relationship_id"]
        peer=contact(store,rid); store._contact(rid,peer,("active",))
        packet={"version":1,"type":"reference_request","relationship_id":rid,"message_id":m["id"],"reference_id":m["reference"]["id"]}
        response=post_peer(peer["endpoint"],"reference-content",packet,identity_credentials(store,creds));validate(response,"reference_content")
        raw=unb64(response["content"],699056)
        if response["reference"]!=m["reference"] or len(raw)!=m["reference"]["size"] or hashlib.sha256(raw).hexdigest()!=m["reference"]["sha256"]:
            raise ValueError("reference content mismatch")
        return response
    fields = {"read":{"message_id"}, "read-note":{"relationship_id"}, "identity": set(), "offer": set(), "claim": {"offer"}, "approve": {"relationship_id","claimant"},
              "send": {"relationship_id","body"}, "note": {"relationship_id","text"}, "block": {"relationship_id"},
              "claimant":{"relationship_id"}, "profile":{"relationship_id","id","base_revision","name","description"},
              "deliver": {"message_id"}, "register": {"relationship_id"}, "deliver-rotation": {"relationship_id","key_version"}, "deliver-endpoint":{"relationship_id","endpoint_epoch"}}
    if op not in fields or set(data) != fields[op]:
        raise ValueError("unexpected owner operation or fields")
    if op == "identity":
        return store.identity
    if op in ("offer", "claim"):
        pem, leaf = identity_credentials(store, creds)
        key = serialization.load_pem_private_key(pem, password=None)
        if op == "offer":
            return offer(store, key, leaf, now)
        packet = request_enrollment(store, data["offer"], key, leaf, now)
        peer = contact(store, packet["relationship_id"])
        result = post_peer(peer["endpoint"], "claims", packet)
        if result != {"relationship_id":packet["relationship_id"],"state":"claimed"}:
            raise ValueError("invalid claim receipt")
        return result
    if op == "deliver":
        return deliver_message(store, data["message_id"], creds)
    if op == "read":
        with store.db:
            row = store.db.execute("""UPDATE messages SET read_at=COALESCE(read_at,?)
                                      WHERE id=? AND direction='inbound' RETURNING read_at""",
                                   (now, data["message_id"])).fetchone()
            if row is None:
                raise ValueError("unknown inbound message")
        return {"message_id":data["message_id"], "read_at":row[0]}
    rid = data["relationship_id"]
    if op == "read-note":
        contact(store, rid)
        row = store.db.execute("SELECT private_note FROM contact_notes WHERE contact_id=?", (rid,)).fetchone()
        return {"relationship_id":rid, "text":row[0] if row else ""}
    if op == "claimant":
        row = store.db.execute("""SELECT claimant_identity FROM enrollment_claims JOIN invitations
                                  ON invitations.id=enrollment_claims.contact_id
                                  WHERE invitations.id=? AND state='claimed' AND expires_at>?""", (rid,now)).fetchone()
        if row is None:
            raise ValueError("no pending claimant")
        return json.loads(row[0])
    if op == "profile":
        peer = contact(store, rid)
        store._contact(rid, peer, ("active",))
        change = dict(data, type="profile_change", version=1, actor_id=store.id)
        validate(change, "profile_change")
        issuer = store._registration(rid)["issuer_id"] == store.id
        if issuer:
            store.profile_change(change, peer, now, owner=True)
        response = post_peer(peer["endpoint"], "profiles", change, identity_credentials(store, creds))
        if response != change:
            raise ValueError("invalid profile confirmation")
        return change if issuer else store.profile_change(change, peer, now)
    if op == "deliver-endpoint":
        peer = contact(store, rid)
        store._contact(rid, peer, ("active",))
        row = store.db.execute("SELECT envelope FROM endpoint_notices WHERE contact_id=? AND epoch=?",
                               (rid, data["endpoint_epoch"])).fetchone()
        if row is None:
            raise ValueError("unknown endpoint notice")
        notice = json.loads(row[0])
        reply = post_peer(peer["endpoint"], "endpoint-migrations", notice, identity_credentials(store, creds))
        if reply != {"relationship_id":rid, "endpoint_epoch":data["endpoint_epoch"]}:
            raise ValueError("invalid endpoint receipt")
        with store.db:
            store.db.execute("UPDATE endpoint_notices SET acknowledged_at=COALESCE(acknowledged_at,?) WHERE contact_id=? AND epoch=?",
                             (now, rid, data["endpoint_epoch"]))
        return reply
    if op in ("register","deliver-rotation"):
        peer = contact(store, rid)
        if op == "deliver-rotation":
            store._contact(rid, peer, ("active",))
            row = store.db.execute("SELECT envelope FROM rotation_notices WHERE contact_id=? AND key_version=?",
                                   (rid, data["key_version"])).fetchone()
            if row is None:
                raise ValueError("unknown rotation")
            reply = post_peer(peer["endpoint"], "rotations", json.loads(row[0]))
            expected = {"relationship_id":rid, "key_version":data["key_version"]}
        else:
            store._contact(rid, peer, ("pending","active"))
            event = store._registration(rid)
            if event is None:
                raise ValueError("owner-approved registration required")
            if event["issuer_id"] == store.id:
                expected = dict(event, phase="registered")
            else:
                event = dict(event, phase="registered")
                expected = {"relationship_id":rid, "state":"active"}
            reply = post_peer(peer["endpoint"], "registrations", event, identity_credentials(store, creds))
        if reply != expected:
            raise ValueError("invalid peer receipt")
        return reply
    if op == "approve":
        row = store.db.execute("SELECT claimant_identity FROM enrollment_claims WHERE contact_id=?", (rid,)).fetchone()
        if row is None or json.loads(row[0]) != data["claimant"]:
            raise ValueError("claimant does not match reviewed identity")
        return store.approve(rid, data["claimant"], now)
    if op == "send":
        return store.send(rid, data["body"], now)
    contact(store, rid)
    if op == "block":
        store.block(rid)
        return {"state":"blocked"}
    if not isinstance(data["text"], str):
        raise ValueError("expected a private note")
    store.note(rid, data["text"], now)
    return {"state":"saved"}


def contact(store, rid):
    row = store.db.execute("SELECT peer_id,peer_public_key,peer_key_version,peer_endpoint FROM contacts "
                           "WHERE owner_id=? AND id=?", (store.id, rid)).fetchone()
    if not row:
        raise PermissionError("unknown contact")
    return dict(id=row[0],public_key=row[1],key_version=row[2],endpoint=row[3])


def dispatch(store, route, record, verified_der, creds, now):
    if route.startswith("owner/"):
        return owner_operation(store, route[6:], record, creds, now)
    if route == "invite":
        if set(record)!={"token"}:
            raise ValueError("invalid invitation reference request")
        pem, leaf=identity_credentials(store,creds)
        key=serialization.load_pem_private_key(pem,password=None)
        return redeem_reference(store,record["token"],key,leaf,now)
    if route == "claims":
        return enroll_claim(store, record, now)
    if route == "endpoint-migrations":
        return endpoint.apply(store, record, unb64(verified_der,16384), now)
    if route == "rotations":
        apply_rotation(store, record, now)
        return {"relationship_id":record["relationship_id"],"key_version":record["identity"]["key_version"]}
    kind = {"messages":"message", "profiles":"profile_change", "registrations":"relationship", "reference-messages":"reference_message", "reference-capability":"reference_capability", "reference-content":"reference_request"}[route]
    validate(record, kind)
    rid = record["id"] if kind=="relationship" else record["relationship_id"]
    cert = unb64(verified_der, 16384)
    pin = store.db.execute("SELECT certificate FROM contact_certificates WHERE contact_id=?", (rid,)).fetchone()
    if pin is None or not hmac.compare_digest(pin[0], cert):
        raise PermissionError("peer certificate mismatch")
    peer = contact(store, rid)
    # Bind the same certificate to the same version later rechecked within the write transaction.
    public = x509.load_der_x509_certificate(cert).public_key()
    if key_id(public) != peer["public_key"]:
        raise PermissionError("peer key mismatch")
    if kind == "relationship":
        return store.register(record, peer, now) or {"relationship_id":rid,"state":"active"}
    if kind == "profile_change":
        return store.profile_change(record, peer, now)
    if kind == "reference_capability":
        store._contact(rid,peer,("active",))
        return {"profile":book.PROFILE}
    if kind == "reference_request":
        return book.read_reference(store,record,peer)
    return store.receive(record, peer, now,kind)


class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        store = None
        try:
            if not self.path.startswith("/v1/"):
                raise KeyError("unknown route")
            length = int(self.headers["Content-Length"])
            if not 0 < length <= 1 << 20:
                raise ValueError("invalid size")
            data = json.loads(self.rfile.read(length).decode(), object_pairs_hook=unique_keys)
            if not isinstance(data, dict):
                raise ValueError("object required")
            store = open_installation(self.server.database, self.server.owner, self.server.credentials)
            if self.headers.get("Cypher-Resource") != store.identity["endpoint"]:
                raise PermissionError("gateway resource differs from installation endpoint")
            reply = dispatch(store, self.path[4:], data, self.headers.get("Cypher-Peer-DER"),
                             self.server.credentials, int(time.time()))
            status = 200
        except PermissionError:
            status,reply = 403, {"error":"denied"}
        except MessageConflict:
            status,reply = 409, {"error":"conflicting message"}
        except (ValueError, TypeError, KeyError, ValidationError, InvalidSignature,
                jwt.InvalidTokenError, x509.ExtensionNotFound, UnsupportedAlgorithm, RecursionError, sqlite3.IntegrityError, storage.cipher.IntegrityError):
            status,reply = 400, {"error":"invalid operation"}
        except (OSError, sqlite3.Error, storage.cipher.Error, RuntimeError):
            status,reply = 503, {"error":"local service unavailable"}
        finally:
            if store:
                store.db.close()
        body = encode(reply)
        self.send_response(status)
        self.send_header("Content-Type","application/json")
        self.send_header("Content-Length",str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


class Server(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
    # A peer delivery may arrive while this installation awaits its own receipt.
    # Bound the number of outstanding calls at the local socket.
    daemon_threads = False

    def __init__(self, *args):
        self.capacity = threading.BoundedSemaphore(16)
        super().__init__(*args)

    def process_request(self, request, address):
        self.capacity.acquire()
        try:
            super().process_request(request, address)
        except BaseException:
            self.capacity.release()
            raise

    def process_request_thread(self, request, address):
        try:
            super().process_request_thread(request, address)
        finally:
            self.capacity.release()

    def get_request(self):
        conn, address = super().get_request()
        conn.settimeout(10)
        return conn,address


def require_private_directory(directory):
    info = directory.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077:
        raise PermissionError("use a private service directory")


def main():
    p=argparse.ArgumentParser()
    p.add_argument("--socket", required=True, type=Path)
    p.add_argument("--database", required=True, type=Path)
    p.add_argument("--owner", required=True)
    args=p.parse_args()
    os.umask(0o077)
    for directory in [args.socket.parent, args.database.parent]:
        require_private_directory(directory)
    open_installation(args.database,args.owner,os.environ["CREDENTIALS_DIRECTORY"]).db.close()
    def stop(*_):
        raise SystemExit(0)
    signal.signal(signal.SIGTERM, stop)
    with Server(str(args.socket), Handler) as server:
        server.database,server.owner,server.credentials=args.database,args.owner,os.environ["CREDENTIALS_DIRECTORY"]
        try:
            server.serve_forever()
        finally:
            args.socket.unlink(missing_ok=True)


if __name__ == "__main__":
    main()
