"""Established-peer delivery profile. Only used by the local conformance harness."""
import base64
import json
import ssl

from cryptography import x509
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

from reference import unique_keys, validate


def authenticated_peer(installation, channel, rid, states):
    """Authenticate a peer from the terminating TLS socket and the local contact row."""
    if (not channel.server_side or channel.version() != "TLSv1.3"
            or channel.context.verify_mode != ssl.CERT_REQUIRED or channel.session_reused):
        raise PermissionError("full client-authenticated TLS required")
    leaf = x509.load_der_x509_certificate(channel.getpeercert(binary_form=True))
    key = leaf.public_key()
    if not isinstance(key, Ed25519PublicKey):
        raise PermissionError("peer identity key required")
    raw = key.public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    presented = base64.urlsafe_b64encode(raw).decode().rstrip("=")

    contact = installation.db.execute(
        """SELECT status,peer_id,peer_public_key,peer_key_version,peer_endpoint FROM contacts
           WHERE id=? AND owner_id=?""", (rid, installation.id)
    ).fetchone()
    if contact is None or contact["status"] not in states or contact["peer_public_key"] != presented:
        raise PermissionError("peer denied")
    return dict(id=contact["peer_id"], public_key=presented, key_version=contact["peer_key_version"],
                endpoint=contact["peer_endpoint"])


def receive_message(installation, channel, payload, now):
    message = json.loads(payload.decode("utf-8"), object_pairs_hook=unique_keys)
    validate(message, "message")
    peer = authenticated_peer(installation,channel,message["relationship_id"],("active",))
    if message["sender_id"] != peer["id"] or message["recipient_id"] != installation.id:
        raise PermissionError("peer denied")
    return installation.receive(message,peer,now)


def receive_registration(installation, channel, payload, now):
    event = json.loads(payload.decode("utf-8"), object_pairs_hook=unique_keys)
    validate(event,"relationship")
    peer = authenticated_peer(installation,channel,event["id"],("pending","active"))
    response = installation.register(event,peer,now)
    return response or {"relationship_id":event["id"],"state":"active"}
