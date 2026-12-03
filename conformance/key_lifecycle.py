"""Owner-side identity custody and peer enrollment/rotation for the v1 reference."""
import base64
import datetime as dt
import hashlib
import hmac
import json
import re
from urllib.parse import urlsplit

import jwt
from cryptography import x509
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey
from cryptography.x509.oid import ExtendedKeyUsageOID

from reference import unique_keys, encode, validate


def b64(data):
    return base64.urlsafe_b64encode(data).decode().rstrip("=")


def unb64(value, maximum):
    if not isinstance(value, str) or len(value) > maximum or not re.fullmatch(r"[A-Za-z0-9_-]+", value):
        raise ValueError("invalid encoded value")
    raw = base64.urlsafe_b64decode(value + "=" * (-len(value) % 4))
    if b64(raw) != value:
        raise ValueError("noncanonical encoded value")
    return raw


def key_id(key):
    return b64(key.public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw))


def identity_key(identity):
    validate(identity, "identity")
    endpoint = urlsplit(identity["endpoint"])
    if (not endpoint.hostname or endpoint.scheme != "https" or endpoint.username is not None
            or endpoint.password is not None or endpoint.query or endpoint.fragment):
        raise ValueError("invalid peer endpoint")
    return Ed25519PublicKey.from_public_bytes(unb64(identity["public_key"], 43))


def certificate_key(der, identity, now):
    expected = identity_key(identity)
    cert = x509.load_der_x509_certificate(der)
    key = cert.public_key()
    if (not isinstance(key, Ed25519PublicKey) or key_id(key) != key_id(expected)
            or cert.issuer != cert.subject or cert.public_bytes(serialization.Encoding.DER) != der
            or cert.extensions.get_extension_for_class(x509.BasicConstraints).value.ca
            or ExtendedKeyUsageOID.CLIENT_AUTH not in cert.extensions.get_extension_for_class(x509.ExtendedKeyUsage).value):
        raise ValueError("invalid identity certificate")
    # The leaf is the local trust anchor. Prove it is the advertised self-signed leaf.
    key.verify(cert.signature, cert.tbs_certificate_bytes)
    instant = dt.datetime.fromtimestamp(now, dt.timezone.utc).replace(tzinfo=None)
    if not cert.not_valid_before <= instant < cert.not_valid_after:
        raise ValueError("identity certificate outside validity")
    return key


def sign(key, claims, purpose):
    return jwt.encode(claims, key, algorithm="EdDSA", headers={"typ":purpose})


def verify(proof, key, expected, purpose):
    if not isinstance(proof, str) or len(proof)>32768:
        raise ValueError("invalid proof length")
    header, payload, _ = proof.split(".")
    if json.loads(unb64(header, 1024), object_pairs_hook=unique_keys) != {"typ":purpose,"alg":"EdDSA"}:
        raise ValueError("incorrect signature profile")
    # Reject duplicate member names even if the JOSE implementation would accept them.
    json.loads(unb64(payload, 24576), object_pairs_hook=unique_keys)
    claims = jwt.decode(proof, key, algorithms=["EdDSA"], audience=expected["aud"], issuer=expected["iss"])
    if encode(claims) != encode(expected):
        raise ValueError("proof does not bind these fields")


def claims_for(identity, der, rid, audience):
    return dict(iss=identity["id"], aud=audience, identity=identity, relationship_id=rid,
                certificate_sha256=hashlib.sha256(der).hexdigest())


def _signed_offer(issuer, key, der, invite):
    claims = claims_for(issuer.identity, der, invite["id"], issuer.id)
    claims.update(created_at=invite["created_at"], expires_at=invite["expires_at"],
                  token_sha256=hashlib.sha256(invite["token"].encode()).hexdigest())
    return dict(version=1,type="enrollment_offer",invitation=invite, certificate=b64(der), proof=sign(key, claims, "cypher-offer-v1"))


def offer(issuer, key, der, now):
    certificate_key(der, issuer.identity, now)
    if key_id(key.public_key()) != issuer.identity["public_key"]:
        raise ValueError("incorrect issuer key")
    return _signed_offer(issuer, key, der, issuer.issue(now))


def offer_reference(issuer, key, der, now):
    """Opt in one ordinary signed offer to one-time reference redemption."""
    packet = offer(issuer, key, der, now)
    rid = packet["invitation"]["id"]
    with issuer.db:
        issuer.db.execute("BEGIN IMMEDIATE")
        issuer._check_local_key()
        if not issuer.db.execute("SELECT 1 FROM invitations WHERE id=? AND issuer_id=? AND state='issued' AND expires_at>?",
                                 (rid,issuer.id,now)).fetchone():
            raise ValueError("invitation unavailable")
        issuer.db.execute("INSERT INTO invitation_references(invitation_id,offer_digest) VALUES (?,?)",
                          (rid,hashlib.sha256(encode(packet)).digest()))
    return packet


def redeem_reference(issuer, token, key, der, now):
    """One-time fetch, not a relationship claim. Reconstruct the exact offer."""
    if len(unb64(token,43)) != 32:
        raise ValueError("invitation unavailable")
    certificate_key(der, issuer.identity, now)
    if key_id(key.public_key()) != issuer.identity["public_key"]:
        raise ValueError("incorrect issuer key")
    with issuer.db:
        issuer.db.execute("BEGIN IMMEDIATE")
        issuer._check_local_key()
        row = issuer.db.execute("""SELECT i.id,i.created_at,i.expires_at,r.offer_digest
            FROM invitations i JOIN invitation_references r ON r.invitation_id=i.id
            WHERE i.token_digest=? AND i.issuer_id=? AND i.state='issued'
            AND i.created_at<=? AND i.expires_at>? AND r.redeemed_at IS NULL""",
            (hashlib.sha256(token.encode()).digest(),issuer.id,now,now)).fetchone()
        if row is None:
            raise ValueError("invitation unavailable")
        invite = dict(version=1,type="invitation",id=row["id"],issuer=issuer.identity,
                      token=token,created_at=row["created_at"],expires_at=row["expires_at"])
        packet = _signed_offer(issuer,key,der,invite)
        # Never return a different offer if the identity/certificate changed.
        if not hmac.compare_digest(hashlib.sha256(encode(packet)).digest(),row["offer_digest"]):
            raise ValueError("invitation unavailable")
        changed = issuer.db.execute("UPDATE invitation_references SET redeemed_at=? WHERE invitation_id=? AND redeemed_at IS NULL",
                                    (now,row["id"]))
        if changed.rowcount != 1:
            raise ValueError("invitation unavailable")
    return packet


def verify_offer(packet, now):
    """Check a signed offer locally, without contacting its issuer or writing state."""
    validate(packet,"enrollment_offer")
    invite = packet["invitation"]
    validate(invite, "invitation")
    issuer = invite["issuer"]
    leaf = unb64(packet["certificate"], 16384)
    public = certificate_key(leaf, issuer, now)
    claims = claims_for(issuer, leaf, invite["id"], issuer["id"])
    claims.update(created_at=invite["created_at"], expires_at=invite["expires_at"],
                  token_sha256=hashlib.sha256(invite["token"].encode()).hexdigest())
    verify(packet["proof"], public, claims, "cypher-offer-v1")
    if invite["expires_at"] != invite["created_at"] + 300 or not invite["created_at"] <= now < invite["expires_at"]:
        raise ValueError("expired or invalid invitation")
    return invite, leaf


def request_enrollment(claimant, packet, key, der, now):
    """Claimant owner follows a privately received offer and persists its issuer pin."""
    invite, leaf = verify_offer(packet, now)
    issuer = invite["issuer"]
    certificate_key(der, claimant.identity, now)
    if key_id(key.public_key()) != claimant.identity["public_key"]:
        raise ValueError("incorrect claimant key")
    claimant.request(invite, now, certificate=leaf)
    claims = claims_for(claimant.identity, der, invite["id"], issuer["id"])
    claims.update(token_sha256=hashlib.sha256(invite["token"].encode()).hexdigest())
    return dict(version=1,type="enrollment_claim",relationship_id=invite["id"], token=invite["token"], identity=claimant.identity,
                certificate=b64(der), proof=sign(key, claims, "cypher-claim-v1"))


def enroll_claim(issuer, packet, now):
    """Narrow server-authenticated HTTPS onboarding operation; returns only pending state."""
    validate(packet,"enrollment_claim")
    peer = packet["identity"]
    leaf = unb64(packet["certificate"], 16384)
    key = certificate_key(leaf, peer, now)
    rid, token = packet["relationship_id"], packet["token"]
    unb64(token, 43)
    claims = claims_for(peer, leaf, rid, issuer.id)
    claims.update(token_sha256=hashlib.sha256(token.encode()).hexdigest())
    verify(packet["proof"], key, claims, "cypher-claim-v1")
    issuer.claim(rid, token, peer, now, certificate=leaf, claim_digest=hashlib.sha256(encode(packet)).digest())
    return dict(relationship_id=rid, state="claimed")


def trusted_client_pem(installation):
    rows = installation.db.execute("""SELECT certificate FROM contact_certificates k
        JOIN contacts c ON c.id=k.contact_id WHERE c.owner_id=? AND c.status IN ('pending','active')""",
        (installation.id,))
    return b"".join(x509.load_der_x509_certificate(row[0]).public_bytes(serialization.Encoding.PEM)
                    for row in rows).decode()


def rotate_owner(installation, old_key, new_key, new_der, now):
    """Caller durably stages new private key first. Persist exact per-contact notices before switching."""
    old = installation.identity
    if key_id(old_key.public_key()) != old["public_key"]:
        raise ValueError("current identity key required")
    after = dict(old, public_key=key_id(new_key.public_key()), key_version=old["key_version"]+1)
    certificate_key(new_der, after, now)
    if after["public_key"] == old["public_key"]:
        raise ValueError("rotation requires a distinct key")
    db = installation.db
    with db:
        db.execute("BEGIN IMMEDIATE")
        if db.execute("""SELECT 1 FROM endpoint_notices n JOIN contacts c ON c.id=n.contact_id
                      WHERE c.status='active' AND n.acknowledged_at IS NULL""").fetchone():
            raise ValueError("deliver endpoint notices before key rotation")
        if db.execute("SELECT 1 FROM contacts WHERE status='pending'").fetchone():
            raise ValueError("complete or explicitly block pending registrations before rotation")
        changed = db.execute("UPDATE identity SET public_key=?,key_version=? WHERE id=? AND public_key=? AND key_version=?",
                             (after["public_key"],after["key_version"],old["id"],old["public_key"],old["key_version"]))
        if not changed.rowcount:
            raise ValueError("stale owner key")
        db.execute("UPDATE invitations SET state='revoked' WHERE state='issued'")
        for row in db.execute("SELECT id,peer_id FROM contacts WHERE status='active'"):
            claims = claims_for(after, new_der, row["id"], row["peer_id"])
            claims.update(previous_key=old["public_key"], previous_version=old["key_version"])
            notice = dict(version=1,type="key_rotation",relationship_id=row["id"], identity=after, certificate=b64(new_der),
                          previous_key=old["public_key"], previous_version=old["key_version"],
                          previous_proof=sign(old_key, claims, "cypher-rotate-old-v1"),
                          next_proof=sign(new_key, claims, "cypher-rotate-new-v1"))
            db.execute("INSERT INTO rotation_notices VALUES(?,?,?)", (row["id"],after["key_version"],encode(notice)))
    installation.identity = after


def apply_rotation(receiver, notice, now):
    validate(notice,"key_rotation")
    rid, after = notice["relationship_id"], notice["identity"]
    der = unb64(notice["certificate"], 16384)
    new_key = certificate_key(der, after, now)
    previous = notice["previous_key"]
    version = notice["previous_version"]
    if type(version) is not int or version < 1 or after["key_version"] != version+1 or after["public_key"] == previous:
        raise ValueError("invalid version transition")
    claims = claims_for(after, der, rid, receiver.id)
    claims.update(previous_key=previous, previous_version=version)
    verify(notice["previous_proof"], Ed25519PublicKey.from_public_bytes(unb64(previous,43)), claims, "cypher-rotate-old-v1")
    verify(notice["next_proof"], new_key, claims, "cypher-rotate-new-v1")
    event_id = f"peer-key:{rid}:{after['key_version']}"
    db = receiver.db
    with db:
        db.execute("BEGIN IMMEDIATE")
        row = db.execute("SELECT * FROM contacts WHERE id=? AND owner_id=? AND status='active'", (rid,receiver.id)).fetchone()
        if row is None or (row["peer_id"],row["peer_endpoint"]) != (after["id"],after["endpoint"]):
            raise ValueError("active relationship required")
        if (row["peer_key_version"],row["peer_public_key"]) == (after["key_version"],after["public_key"]):
            stored=db.execute("SELECT event_envelope FROM contact_events WHERE id=?", (event_id,)).fetchone()
            if stored and stored[0] == encode(notice):
                return
        if (row["peer_key_version"],row["peer_public_key"]) != (version,previous):
            raise ValueError("stale or conflicting key transition")
        db.execute("UPDATE contacts SET peer_public_key=?,peer_key_version=?,updated_at=? WHERE id=?",
                   (after["public_key"],after["key_version"],now,rid))
        db.execute("INSERT OR REPLACE INTO contact_certificates VALUES(?,?)", (rid,der))
        db.execute("INSERT INTO contact_events VALUES(?,?,'peer-key',?,?,?,?)",
                   (event_id,rid,after["id"],after["key_version"],now,encode(notice)))


def backup_key(installation, key, password):
    current = installation.db.execute("SELECT public_key,key_version FROM identity WHERE id=?", (installation.id,)).fetchone()
    if (len(password) < 16 or tuple(current) != (key_id(key.public_key()), installation.identity["key_version"])):
        raise ValueError("current key and a strong recovery secret required")
    return key.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8,
                             serialization.BestAvailableEncryption(password))


def recover_key(installation, encrypted, password):
    if not encrypted.startswith(b"-----BEGIN ENCRYPTED PRIVATE KEY-----"):
        raise ValueError("encrypted PKCS8 required")
    key = serialization.load_pem_private_key(encrypted, password=password)
    row = installation.db.execute("SELECT public_key,key_version FROM identity WHERE id=?", (installation.id,)).fetchone()
    if (not isinstance(key, Ed25519PrivateKey) or not hmac.compare_digest(key_id(key.public_key()),row["public_key"])
            or row["key_version"] != installation.identity["key_version"]):
        raise ValueError("backup does not match current identity")
    return key
