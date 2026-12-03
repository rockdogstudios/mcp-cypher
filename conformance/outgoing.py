"""Outbound HTTPS for an owner-consented peer, using the installation's pinned endpoint."""
import http.client
import ipaddress
import json
import os
import socket
import ssl
from urllib.parse import urlsplit, urlunsplit
import posixpath
import re

from cryptography import x509
from cryptography.hazmat.primitives import serialization

from reference import unique_keys, encode


class PeerConnection(http.client.HTTPSConnection):
    """Connect to a checked address while verifying TLS against the enrolled hostname."""

    def __init__(self, endpoint, url, context):
        super().__init__(url.hostname, url.port or 443, context=context, timeout=4)
        self.endpoint = endpoint

    def connect(self):
        exceptions = json.loads(os.environ.get("CYPHER_PRIVATE_PEERS", "{}"))
        if not isinstance(exceptions, dict):
            raise ValueError("invalid private peer configuration")
        addresses = exceptions.get(self.endpoint, [])
        if not isinstance(addresses, list):
            raise ValueError("invalid private peer address list")
        allowed = {ipaddress.ip_address(value) for value in addresses}
        targets = socket.getaddrinfo(self.host, self.port, type=socket.SOCK_STREAM)
        for _, _, _, _, address in targets:
            ip = ipaddress.ip_address(address[0])
            ip = getattr(ip, "ipv4_mapped", None) or ip
            if ip.is_multicast or ip.is_unspecified or (not ip.is_global and ip not in allowed):
                raise PermissionError("peer address outside installation egress policy")
        last_error = OSError("peer has no address")
        for family, kind, protocol, _, address in targets:
            raw = socket.socket(family, kind, protocol)
            try:
                raw.settimeout(self.timeout)
                raw.connect(address)
            except OSError as error:
                raw.close()
                last_error = error
                continue
            try:
                self.sock = self._context.wrap_socket(raw, server_hostname=self.host)
                return
            except BaseException:
                raw.close()
                raise
        raise last_error


def post_peer(endpoint, route, packet, identity_credentials=None):
    if route not in {"claims", "registrations", "rotations", "messages", "profiles", "reference-messages", "reference-capability", "reference-content", "invite", "endpoint-migrations"}:
        raise ValueError("unknown peer operation")
    url = urlsplit(endpoint)
    if (url.scheme != "https" or not url.hostname or url.username is not None or
            url.password is not None or url.query or url.fragment):
        raise ValueError("invalid enrolled endpoint")
    tls = ssl.create_default_context()
    tls.minimum_version = ssl.TLSVersion.TLSv1_3
    tls.maximum_version = ssl.TLSVersion.TLSv1_3
    if identity_credentials:
        key, der = identity_credentials
        cert = x509.load_der_x509_certificate(der).public_bytes(serialization.Encoding.PEM)
        # OpenSSL takes a filename. The descriptor has no persistent filesystem name.
        fd = os.memfd_create("cypher-client", os.MFD_CLOEXEC)
        with os.fdopen(fd, "wb") as memory:
            memory.write(cert + key)
            memory.flush()
            tls.load_cert_chain(f"/proc/self/fd/{fd}")
    conn = PeerConnection(endpoint, url, tls)
    try:
        conn.request("POST", url.path.rstrip("/") + "/v1/" + route, encode(packet),
                     {"Content-Type":"application/json"})
        response = conn.getresponse()
        if response.status != 200:
            raise ConnectionError("peer did not accept operation")
        body = response.read((1 << 20) + 1)
        if len(body) > 1 << 20:
            raise ValueError("oversized peer response")
        return json.loads(body.decode(), object_pairs_hook=unique_keys)
    except http.client.HTTPException as error:
        raise ConnectionError("peer exchange interrupted") from error
    finally:
        conn.close()


def resolve_invitation_reference(reference, own_endpoint):
    """Resolve only the explicit v1 invitation form through existing peer HTTPS.

    The fragment is local to the agent. The request body contains the single
    invitation capability and no identity certificate or owner authorization.
    """
    if not isinstance(reference,str) or not 1 <= len(reference) <= 384 or any(ord(c)<33 or ord(c)>126 for c in reference):
        raise ValueError("invalid invitation reference")
    url=urlsplit(reference)
    suffix="/v1/invite"
    if (url.scheme!="https" or not url.hostname or url.username is not None or url.password is not None
            or url.query or "?" in reference or "%" in url.path or "\\" in reference
            or not url.path.endswith(suffix) or not re.fullmatch(r"[A-Za-z0-9_-]{43}",url.fragment)):
        raise ValueError("invalid invitation reference")
    # Match the canonical base URI rules used by the installation gateway.
    base=url.path[:-len(suffix)]
    if base and (not base.startswith("/") or base.endswith("/") or posixpath.normpath(base)!=base or "//" in base):
        raise ValueError("invalid invitation reference")
    if url.port is not None and not 1 <= url.port <= 65535:
        raise ValueError("invalid invitation reference")
    endpoint=urlunsplit(("https",url.netloc,base,"",""))
    if endpoint==own_endpoint.rstrip("/"):
        raise ValueError("use a recipient installation to review an invitation")
    packet=post_peer(endpoint,"invite",{"token":url.fragment})
    return endpoint, url.fragment, packet
