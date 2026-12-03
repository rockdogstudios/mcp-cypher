"""Disposable HTTPS fixture. The only listener lives on an ephemeral loopback port."""
import datetime
import http.client
import ipaddress
import json
import os
import ssl
import subprocess
import tempfile
import time
import hashlib

import jwt
from cryptography.exceptions import InvalidSignature
from cryptography.fernet import Fernet
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.x509.oid import ExtendedKeyUsageOID, NameOID
from jsonschema import ValidationError

from peer_https import receive_message, receive_registration, unique_keys
from key_lifecycle import (apply_rotation, backup_key, enroll_claim, key_id, offer, recover_key,
                           request_enrollment, rotate_owner, trusted_client_pem)
from recovery import restore_checkpoint, seal_checkpoint
from reference import Installation, MessageConflict, ROOT, encode, new_identity


def credential(folder, name, key, usage):
    now = datetime.datetime.now(datetime.timezone.utc)
    subject = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, name)])
    cert = (x509.CertificateBuilder().subject_name(subject).issuer_name(subject)
            .public_key(key.public_key()).serial_number(x509.random_serial_number())
            .not_valid_before(now - datetime.timedelta(hours=2))
            .not_valid_after(now + datetime.timedelta(hours=2))
            .add_extension(x509.BasicConstraints(ca=False, path_length=None), critical=True)
            .add_extension(x509.ExtendedKeyUsage([usage]), critical=False))
    if usage == ExtendedKeyUsageOID.SERVER_AUTH:
        cert = cert.add_extension(x509.SubjectAlternativeName(
            [x509.IPAddress(ipaddress.ip_address("127.0.0.1")),x509.DNSName("cypher-release.test")]), critical=False)
    cert_file = folder / (name + ".pem")
    cert_file.write_bytes(cert.sign(key, None if isinstance(key, Ed25519PrivateKey) else hashes.SHA256()).public_bytes(serialization.Encoding.PEM))
    key_file = folder / (name + ".key")
    key_file.touch(mode=0o600)
    key_file.write_bytes(key.private_bytes(serialization.Encoding.PEM,
                                           serialization.PrivateFormat.PKCS8,
                                           serialization.NoEncryption()))
    return cert_file, key_file


class DeliveryFixture(BaseHTTPRequestHandler):
    # This fixture tests the fixed-length HTTP/1.1 representation of the profile.
    def do_POST(self):
        allowed = ("/cypher/v1/claims","/cypher/v1/rotations") if self.server.bootstrap else ("/cypher/v1/messages","/cypher/v1/registrations")
        if self.path not in allowed:
            self.send_error(404)
            return
        if self.headers.get_content_type() != "application/json":
            self.send_error(415)
            return
        lengths = self.headers.get_all("Content-Length", [])
        if (self.headers.get("Transfer-Encoding") is not None or len(lengths) != 1
                or not lengths[0].isascii() or not lengths[0].isdigit() or len(lengths[0]) > 7):
            self.send_error(400)
            return
        size = int(lengths[0])
        if size > 1024 * 1024:
            self.send_error(413)
            return
        install = Installation(self.server.db_path, self.server.identity)
        try:
            payload = self.rfile.read(size)
            if self.server.bootstrap:
                packet = json.loads(payload.decode("utf-8"), object_pairs_hook=unique_keys)
                if self.path.endswith("/claims"):
                    ack = enroll_claim(install, packet, self.server.clock())
                else:
                    apply_rotation(install, packet, self.server.clock())
                    ack = {"relationship_id":packet["relationship_id"],"key_version":packet["identity"]["key_version"]}
            elif self.path.endswith("/registrations"):
                ack = receive_registration(install, self.connection, payload, self.server.clock())
            else:
                ack = receive_message(install, self.connection, payload, self.server.clock())
        except PermissionError:
            self.send_error(403)
            return
        except MessageConflict:
            self.send_error(409)
            return
        except (ValueError, ValidationError, RecursionError, jwt.InvalidTokenError, InvalidSignature,
                x509.ExtensionNotFound, TypeError, KeyError):
            self.send_error(400)
            return
        finally:
            install.db.close()
        body = encode(ack)
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


class PeerTLS(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.tmp.cleanup)
        folder = Path(cls.tmp.name)
        cls.go_client = folder / "sender"
        env = dict(os.environ, GOTOOLCHAIN="local", GOPROXY="off", CGO_ENABLED="0")
        env.setdefault("GOCACHE", str(folder / "go-cache"))
        subprocess.run(["go", "build", "-o", cls.go_client, ROOT / "conformance/https_client.go"],
                       env=env, check=True)

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        folder = Path(tmp.name)
        server = HTTPServer(("127.0.0.1", 0), DeliveryFixture)
        self.addCleanup(server.server_close)
        self.folder = folder
        self.port = server.server_port
        self.endpoint = f"https://127.0.0.1:{self.port}/cypher"
        alice_server = HTTPServer(("127.0.0.1", 0), DeliveryFixture)
        self.addCleanup(alice_server.server_close)
        key, alice = new_identity("Alice", "Reader", f"https://127.0.0.1:{alice_server.server_port}/cypher")
        issuer_key, bob = new_identity("Bob", "Reader", self.endpoint)
        self.key = key
        self.server_cert, server_key = credential(folder, "service", Ed25519PrivateKey.generate(),
                                                  ExtendedKeyUsageOID.SERVER_AUTH)
        self.client_creds = credential(folder, "alice", key, ExtendedKeyUsageOID.CLIENT_AUTH)
        self.other_creds = credential(folder, "other", Ed25519PrivateKey.generate(),
                                      ExtendedKeyUsageOID.CLIENT_AUTH)
        self.context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        self.context.minimum_version = ssl.TLSVersion.TLSv1_3
        self.context.num_tickets = 0
        self.context.verify_mode = ssl.CERT_REQUIRED
        self.context.load_cert_chain(self.server_cert, server_key)
        server.db_path, server.identity = folder / "bob.sqlite", bob
        server.clock = lambda: self.now
        server.bootstrap = False
        self.now = int(time.time())
        self.b = Installation(server.db_path, bob)
        self.a = Installation(folder / "alice.sqlite", alice)
        self.addCleanup(self.a.db.close)
        self.addCleanup(self.b.db.close)

        bootstrap = HTTPServer(("127.0.0.1", 0), DeliveryFixture)
        self.bootstrap_port = bootstrap.server_port
        self.addCleanup(bootstrap.server_close)
        bootstrap.bootstrap, bootstrap.clock = True, server.clock
        bootstrap.db_path, bootstrap.identity = server.db_path, bob
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.minimum_version = ssl.TLSVersion.TLSv1_3
        context.load_cert_chain(self.server_cert, server_key)
        bootstrap.socket = context.wrap_socket(bootstrap.socket, server_side=True)
        self.start_listener(bootstrap)

        issuer_file, issuer_secret = credential(folder,"bob",issuer_key,ExtendedKeyUsageOID.CLIENT_AUTH)
        self.issuer_key = issuer_key
        self.issuer_der = x509.load_pem_x509_certificate(issuer_file.read_bytes()).public_bytes(serialization.Encoding.DER)
        self.client_der = x509.load_pem_x509_certificate(self.client_creds[0].read_bytes()).public_bytes(serialization.Encoding.DER)
        issued = offer(self.b,issuer_key,self.issuer_der,self.now)
        self.rid = issued["invitation"]["id"]
        self.claim = request_enrollment(self.a,issued,key,self.client_der,self.now)
        status, _ = self.post(encode(self.claim),path="/cypher/v1/claims",bootstrap=True)
        self.assertEqual(status,200)
        self.assertEqual(self.b.db.execute("SELECT status FROM contacts").fetchone()[0],"pending")
        reg = self.b.approve(self.rid,alice,self.now)
        self.context.load_verify_locations(cadata=trusted_client_pem(self.b))
        # A second TLS-trusted fixture exercises the per-relationship authorization check.
        self.context.load_verify_locations(cafile=self.other_creds[0])
        server.socket = self.context.wrap_socket(server.socket, server_side=True)
        self.start_listener(server)
        alice_server.bootstrap = False
        alice_server.clock = server.clock
        alice_server.db_path, alice_server.identity = folder/"alice.sqlite", alice
        alice_ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        alice_ctx.minimum_version = ssl.TLSVersion.TLSv1_3
        alice_ctx.num_tickets = 0
        alice_ctx.verify_mode = ssl.CERT_REQUIRED
        alice_ctx.load_cert_chain(self.server_cert,server_key)
        alice_ctx.load_verify_locations(cadata=trusted_client_pem(self.a))
        alice_server.socket = alice_ctx.wrap_socket(alice_server.socket,server_side=True)
        self.start_listener(alice_server)
        status,ack = self.post(encode(reg),(issuer_file,issuer_secret),path="/cypher/v1/registrations",
                               port=alice_server.server_port)
        self.assertEqual(status,200)
        status,result = self.post(ack,self.client_creds,path="/cypher/v1/registrations")
        self.assertEqual((status,json.loads(result)["state"]),(200,"active"))
        self.message = self.a.send(self.rid, "See you Thursday — 6?", self.now)

    def start_listener(self, server):
        thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.02})
        thread.start()
        self.addCleanup(thread.join, 3)
        self.addCleanup(server.shutdown)

    def post(self, payload, creds=None, path="/cypher/v1/messages", headers=None, bootstrap=False, port=None):
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        context.minimum_version = ssl.TLSVersion.TLSv1_3
        context.load_verify_locations(cafile=self.server_cert)
        if creds:
            context.load_cert_chain(*creds)
        connection = http.client.HTTPSConnection("127.0.0.1", self.bootstrap_port if bootstrap else (port or self.port), context=context, timeout=3)
        try:
            connection.request("POST", path, payload, {"Content-Type": "application/json", **(headers or {})})
            response = connection.getresponse()
            return response.status, response.read()
        finally:
            connection.close()

    def test_go_delivery_and_idempotent_receipt(self):
        target = self.a.db.execute("SELECT peer_endpoint FROM contacts WHERE id=?", (self.rid,)).fetchone()[0]
        result = subprocess.run([self.go_client, target + "/v1/messages", self.server_cert, *self.client_creds],
                                input=encode(self.message), capture_output=True, check=True, timeout=10)
        ack = json.loads(result.stdout)
        self.a.acknowledge(ack, self.b.identity)
        code, duplicate = self.post(encode(self.message), self.client_creds)
        self.assertEqual((code, json.loads(duplicate)), (200, ack))
        self.assertEqual(self.a.queued(), [])
        changed = encode(dict(self.message, body="Different body"))
        self.assertEqual(self.post(changed, self.client_creds)[0], 409)
        self.assertEqual(self.b.db.execute("SELECT count(*) FROM messages").fetchone()[0], 1)

    def test_key_binding_and_owner_boundary(self):
        payload = encode(self.message)
        with self.assertRaises((ssl.SSLError, ConnectionResetError, http.client.RemoteDisconnected)):
            self.post(payload)
        self.assertEqual(self.post(payload, self.other_creds,
                                  headers={"X-Forwarded-Client-Cert": self.a.identity["public_key"]})[0], 403)
        self.assertEqual(self.post(payload, self.client_creds, "/owner/notes")[0], 404)
        duplicate_key = b'{"body":"first",' + payload[1:]
        self.assertEqual(self.post(duplicate_key, self.client_creds)[0], 400)
        self.assertEqual(self.post(encode(dict(self.message, recipient_id=self.a.id)), self.client_creds)[0], 403)
        self.b.block(self.rid)
        self.assertEqual(self.post(payload, self.client_creds)[0], 403)
        self.assertEqual(self.b.db.execute("SELECT count(*) FROM messages").fetchone()[0], 0)

    def test_enrollment_proof_and_expiry(self):
        other_key, other = new_identity("Cal","Poet","https://cal.example/cypher")
        other_cert, _ = credential(self.folder,"cal",other_key,ExtendedKeyUsageOID.CLIENT_AUTH)
        der = x509.load_pem_x509_certificate(other_cert.read_bytes()).public_bytes(serialization.Encoding.DER)
        cal = Installation(self.folder/"cal.sqlite",other)
        self.addCleanup(cal.db.close)
        packet = offer(self.b,self.issuer_key,self.issuer_der,self.now)
        claim = request_enrollment(cal,packet,other_key,der,self.now)
        rejected = dict(claim, identity=dict(other,endpoint="https://wrong.example/cypher"))
        self.assertEqual(self.post(encode(rejected),path="/cypher/v1/claims",bootstrap=True)[0],400)
        self.assertEqual(self.post(encode(dict(claim,certificate=self.claim["certificate"])),path="/cypher/v1/claims",bootstrap=True)[0],400)
        self.assertEqual(self.b.db.execute("SELECT COUNT(*) FROM contact_certificates").fetchone()[0],1)
        self.now += 3600
        self.assertEqual(self.post(encode(claim),path="/cypher/v1/claims",bootstrap=True)[0],400)
        self.now -= 3600
        for _ in range(2):
            self.assertEqual(self.post(encode(claim),path="/cypher/v1/claims",bootstrap=True)[0],200)
        cal.identity = dict(cal.identity, name="Changed after claim")
        changed = request_enrollment(cal,packet,other_key,der,self.now)
        self.assertEqual(self.post(encode(changed),path="/cypher/v1/claims",bootstrap=True)[0],400)
        self.assertEqual(self.post(encode(self.message),bootstrap=True)[0],404)

    def test_ordered_rotation_after_offline_peer(self):
        stale = Installation(self.folder / "alice.sqlite", self.a.identity)
        self.addCleanup(stale.db.close)
        outstanding = offer(self.b, self.issuer_key, self.issuer_der, self.now)
        current_key = self.key
        for version in (2, 3):
            new_key = Ed25519PrivateKey.generate()
            certificate, _ = credential(self.folder, f"alice-v{version}", new_key, ExtendedKeyUsageOID.CLIENT_AUTH)
            leaf = x509.load_pem_x509_certificate(certificate.read_bytes()).public_bytes(serialization.Encoding.DER)
            rotate_owner(self.a, current_key, new_key, leaf, self.now)
            current_key = new_key
        with self.assertRaisesRegex(ValueError, "owner key changed"):
            offer(stale, self.key, self.client_der, self.now)
        with self.assertRaisesRegex(ValueError, "owner key changed"):
            request_enrollment(stale, outstanding, self.key, self.client_der, self.now)
        with self.assertRaises(ValueError):
            backup_key(stale, self.key, os.urandom(32))

        first, second = [row[0] for row in self.a.db.execute(
            "SELECT envelope FROM rotation_notices WHERE contact_id=? ORDER BY key_version", (self.rid,))]
        def deliver(notice):
            return self.post(notice, path="/cypher/v1/rotations", bootstrap=True)[0]
        self.assertEqual(deliver(second), 400)
        self.assertEqual(deliver(first), 200)
        self.assertEqual(deliver(second), 200)
        self.assertEqual(deliver(first), 400)
        self.assertEqual(deliver(second), 200)
        peer = self.b.db.execute("SELECT peer_id,peer_public_key,peer_key_version FROM contacts WHERE id=?",
                                 (self.rid,)).fetchone()
        self.assertEqual(tuple(peer), (self.a.id, key_id(current_key.public_key()), 3))

    def test_rotation_and_recovery(self):
        password = os.urandom(32)
        old_backup = backup_key(self.a,self.key,password)
        replacement = Ed25519PrivateKey.generate()
        cred = credential(self.folder,"replacement",replacement,ExtendedKeyUsageOID.CLIENT_AUTH)
        der = x509.load_pem_x509_certificate(cred[0].read_bytes()).public_bytes(serialization.Encoding.DER)
        rotate_owner(self.a,self.key,replacement,der,self.now)
        wrapped = backup_key(self.a,replacement,password)
        self.a.note(self.rid,"Private rehearsal note",self.now)

        # Cold recovery from a quiesced owner checkpoint. Only the vault has these inputs.
        vault = Fernet.generate_key()
        sealed = seal_checkpoint(self.a,vault)
        pin = hashlib.sha256(sealed).hexdigest()
        recovered_db = self.folder/"restored.sqlite"
        args = (vault,self.a.identity,wrapped,password,recovered_db)
        with self.assertRaises(ValueError):
            restore_checkpoint(sealed,"0"*64,*args)
        with self.assertRaises(ValueError):
            restore_checkpoint(sealed,pin,vault,self.a.identity,old_backup,password,recovered_db)
        self.assertFalse(recovered_db.exists())
        self.a.db.close()
        recovered = restore_checkpoint(sealed,pin,*args)
        self.assertEqual(key_id(recovered.public_key()),key_id(replacement.public_key()))
        with self.assertRaises(FileExistsError):
            restore_checkpoint(sealed,pin,*args)
        self.a = Installation(recovered_db,self.a.identity)
        self.addCleanup(self.a.db.close)
        self.assertEqual(self.a.queued(),[self.message])
        self.assertEqual(self.a.db.execute("SELECT private_note FROM contact_notes").fetchone()[0],"Private rehearsal note")
        with self.assertRaises(ValueError):
            recover_key(self.a,wrapped,b"incorrect recovery secret")
        notice = json.loads(self.a.db.execute("SELECT envelope FROM rotation_notices WHERE contact_id=?",(self.rid,)).fetchone()[0])
        path = "/cypher/v1/rotations"
        def rotate(notice):
            return self.post(encode(notice),path=path,bootstrap=True)[0]
        self.assertEqual(rotate(dict(notice,previous_proof=notice["next_proof"])),400)
        self.assertEqual(rotate(dict(notice,next_proof=notice["previous_proof"])),400)
        self.assertEqual(rotate(notice),200)
        self.assertEqual(rotate(notice),200)
        # Even with the old leaf still in a transport cache, its application pin has retired.
        self.context.load_verify_locations(cadata=trusted_client_pem(self.b))
        self.assertEqual(self.post(encode(self.message),self.client_creds)[0],403)
        code,body=self.post(encode(self.message),cred)
        self.assertEqual(code,200)
        self.a.acknowledge(json.loads(body),self.b.identity)
        self.assertEqual(self.a.queued(),[])
        self.b.block(self.rid)
        self.assertEqual(rotate(notice),400)
