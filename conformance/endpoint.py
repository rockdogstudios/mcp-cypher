"""Optional signed endpoint migration; same stable owner and pinned peer key."""
import hmac
import json
from urllib.parse import urlsplit
import posixpath

from key_lifecycle import certificate_key, claims_for, identity_key, key_id, sign, verify
from reference import encode, validate

PURPOSE = "cypher-endpoint-migration-v1"


def canonical(endpoint):
    if not isinstance(endpoint, str) or not 1 <= len(endpoint) <= 2048:
        raise ValueError("invalid canonical endpoint")
    u = urlsplit(endpoint)
    if (u.scheme != "https" or not u.hostname or u.username is not None or u.password is not None
            or u.query or u.fragment or "%" in u.path or u.path.endswith("/")
            or (u.path and posixpath.normpath(u.path) != u.path) or u.port == 0):
        raise ValueError("invalid canonical endpoint")
    return endpoint


def claims(packet, der, audience):
    return dict(claims_for(packet["identity"], der, packet["relationship_id"], audience),
                previous_endpoint=packet["previous_endpoint"], endpoint_epoch=packet["endpoint_epoch"])


def move(store, endpoint, key, der, now):
    """Offline transition after operator-approved relocation; only a new clone is mutated."""
    before = store.identity
    after = dict(before, endpoint=canonical(endpoint))
    if before["endpoint"] == endpoint or key_id(key.public_key()) != before["public_key"]:
        raise ValueError("distinct endpoint and current identity key required")
    certificate_key(der, after, now)
    db = store.db
    with db:
        db.execute("BEGIN IMMEDIATE")
        store._check_local_key()
        if db.execute("SELECT 1 FROM contacts WHERE status='pending'").fetchone():
            raise ValueError("complete or explicitly cancel pending introductions first")
        if db.execute("""SELECT 1 FROM endpoint_notices n JOIN contacts c ON c.id=n.contact_id
                WHERE c.status='active' AND n.acknowledged_at IS NULL""").fetchone():
            raise ValueError("deliver previous endpoint notices before moving again")
        latest = db.execute("SELECT epoch FROM endpoint_epoch WHERE owner_id=?", (store.id,)).fetchone()
        epoch = (latest[0] if latest else 0) + 1
        if epoch > 2147483647:
            raise ValueError("endpoint epoch exhausted")
        for row in db.execute("SELECT id,peer_id FROM contacts WHERE status='active'").fetchall():
            packet = dict(version=1, type="endpoint_migration", relationship_id=row["id"],
                          identity=after, previous_endpoint=before["endpoint"], endpoint_epoch=epoch)
            packet["proof"] = sign(key, claims(packet, der, row["peer_id"]), PURPOSE)
            validate(packet, "endpoint_migration")
            db.execute("INSERT INTO endpoint_notices VALUES(?,?,?,NULL)", (row["id"], epoch, encode(packet)))
        db.execute("INSERT OR REPLACE INTO endpoint_epoch VALUES(?,?)", (store.id, epoch))
        db.execute("UPDATE identity SET endpoint=? WHERE id=?", (endpoint, store.id))
        # Uncommitted offers point to the old installation and cannot be reused.
        db.execute("UPDATE invitations SET state='revoked' WHERE state='issued'")
    store.identity = after
    return {"identity": after, "endpoint_epoch": epoch}


def apply(store, packet, der, now):
    validate(packet, "endpoint_migration")
    identity, rid, epoch = packet["identity"], packet["relationship_id"], packet["endpoint_epoch"]
    canonical(identity["endpoint"])
    canonical(packet["previous_endpoint"])
    if identity["endpoint"] == packet["previous_endpoint"]:
        raise ValueError("endpoint did not change")
    key = certificate_key(der, identity, now)
    verify(packet["proof"], key, claims(packet, der, store.id), PURPOSE)
    db = store.db
    with db:
        db.execute("BEGIN IMMEDIATE")
        row = db.execute("""SELECT c.*,p.certificate FROM contacts c JOIN contact_certificates p
                            ON p.contact_id=c.id WHERE c.id=? AND c.owner_id=? AND c.status='active'""",
                         (rid, store.id)).fetchone()
        if (row is None or not hmac.compare_digest(row["certificate"], der)
                or (row["peer_id"], row["peer_public_key"], row["peer_key_version"]) !=
                (identity["id"], identity["public_key"], identity["key_version"])):
            raise PermissionError("active pinned identity required")
        previous = db.execute("SELECT epoch,envelope FROM peer_endpoint_epoch WHERE contact_id=?", (rid,)).fetchone()
        if previous and previous[0] == epoch and previous[1] == encode(packet) and row["peer_endpoint"] == identity["endpoint"]:
            return {"relationship_id":rid,"endpoint_epoch":epoch}
        if (previous and previous[0] >= epoch) or row["peer_endpoint"] != packet["previous_endpoint"]:
            raise ValueError("stale or misdirected endpoint transition")
        db.execute("UPDATE contacts SET peer_endpoint=?,updated_at=? WHERE id=?", (identity["endpoint"], now, rid))
        db.execute("INSERT OR REPLACE INTO peer_endpoint_epoch VALUES(?,?,?)", (rid, epoch, encode(packet)))
    return {"relationship_id":rid,"endpoint_epoch":epoch}
