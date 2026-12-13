"""Two independent peer implementations behind real TLS. All hosts and credentials are disposable."""
import base64
import hashlib
import http.client
import json
import os
import secrets
import select
import shutil
import socket
import socketserver
import ssl
import subprocess
import tarfile
import tempfile
import threading
import time
import unittest
import zlib
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from urllib.parse import urlencode, urlsplit

from cryptography import x509
from cryptography.fernet import Fernet
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.x509.oid import ExtendedKeyUsageOID as Usage

from key_lifecycle import offer as issue_offer, offer_reference as issue_reference
from reference import Installation, ROOT, encode, validate
from storage import open_installation
import storage
import sqlite3
from test_peer_https import credential


class PassThrough(socketserver.BaseRequestHandler):
    """Direct TCP forwarding. TLS and certificate authentication terminate in the packaged gateway."""
    def handle(self):
        try:
            with socket.create_connection(self.server.target, timeout=4) as upstream:
                streams = {self.request:upstream, upstream:self.request}
                while streams:
                    readable, _, _ = select.select(list(streams), [], [], 8)
                    if not readable:
                        return
                    for incoming in readable:
                        data = incoming.recv(65536)
                        if data:
                            streams[incoming].sendall(data)
                        else:
                            streams.pop(incoming).shutdown(socket.SHUT_WR)
        except OSError:
            return



def private_write(path, data):
    path.touch(mode=0o600)
    path.write_bytes(data)


def stop(proc):
    if proc.poll() is None:
        proc.terminate()
        try:
            proc.wait(timeout=4)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait(timeout=3)
    for stream in (proc.stdin, proc.stdout):
        if stream:
            stream.close()


class Installations(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.bin = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.bin.cleanup)
        root = Path(cls.bin.name)
        archive = root / "component.tar.gz"
        reviewed = os.environ.get("CYPHER_REVIEW_CANDIDATE")
        if reviewed:
            archive = Path(reviewed)
            print("Testing supplied archive SHA-256", hashlib.sha256(archive.read_bytes()).hexdigest(),flush=True)
        else:
            subprocess.run([ROOT/"scripts/build-correspondence", archive], check=True)
        cls.installed = root / "installed"
        with tarfile.open(archive) as package:
            cls.members = [(item.name, item.isfile()) for item in package.getmembers()]
            package.extractall(cls.installed, filter="data")
        cls.gateway = cls.installed / "bin/cypher-gateway"
        cls.version = (cls.installed/"VERSION").read_text().strip()
        cls.admin = cls.installed
        contract_path = cls.installed / "protocol/v1/install.json"
        cls.separate_admin = contract_path.exists() and "offline_admin" in json.loads(contract_path.read_bytes()).get("storage", {})
        if cls.separate_admin:
            companion_path = os.environ.get("CYPHER_OFFLINE_ADMIN_ARCHIVE")
            if not companion_path:
                raise ValueError("Set CYPHER_OFFLINE_ADMIN_ARCHIVE when testing beta.2")
            companion = Path(companion_path)
            cls.admin = root / "offline-admin"
            with tarfile.open(companion) as package:
                package.extractall(cls.admin, filter="data")
            if (cls.admin / "VERSION").read_text().strip() != cls.version:
                raise ValueError("Offline administration tools must match the gateway version")
        cls.native_admin = contract_path.exists() and "-storage-admin backup" in json.loads(contract_path.read_bytes()).get("storage", {}).get("owner_optional_checkpoint", "")
        cls.checkpoint_cli = [cls.gateway, "-storage-admin"] if cls.native_admin else ["python3", cls.admin/"runtime/checkpoint.py"]
        cls.native = not (cls.installed/"systemd/cypher-backend.service").is_file()
        cls.strict_private_peer_policy = cls.native and (".native." not in cls.version or int(cls.version.rsplit(".",1)[-1]) >= 3)
        cls.setup_supported = (cls.installed/"setup.example.json").is_file()
        cls.second = Path(cls.bin.name)/"second"
        subprocess.run(["go","build","-o",cls.second,ROOT/"conformance/gopair/main.go",ROOT/"conformance/gopair/schema.go"],check=True)

    def start(self, args, env=None, **kwargs):
        proc = subprocess.Popen(args, env={**os.environ, **(env or {})}, **kwargs)
        self.addCleanup(stop,proc)
        return proc

    def setUp(self):
        tmp=tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir=Path(tmp.name)
        self.go_dir=self.dir/"go"
        self.edge_dir=self.dir/"edge-credentials"
        self.keys_dir=self.dir/"owner-credentials"
        for folder in (self.go_dir,self.edge_dir,self.keys_dir):
            folder.mkdir(mode=0o700)
        if self.native:self.edge_dir=self.keys_dir
        private_write(self.keys_dir/storage.KEY_NAME, os.urandom(32))
        self.token=secrets.token_urlsafe(32)
        # Chromium accepts ordinary ECDSA HTTPS certificates; peer signing keys stay Ed25519.
        service_signer=ec.generate_private_key(ec.SECP256R1()) if self._testMethodName in ("test_embedded_owner_lifecycle","test_agent_setup_fresh") else Ed25519PrivateKey.generate()
        service,key=credential(self.dir,"public",service_signer,Usage.SERVER_AUTH)
        self.service=service
        private_write(self.edge_dir/"tls.crt",service.read_bytes())
        private_write(self.edge_dir/"tls.key",key.read_bytes())
        self.go_service,_=credential(self.go_dir,"service",Ed25519PrivateKey.generate(),Usage.SERVER_AUTH)
        shutil.copyfile(service,self.go_dir/"trusted-service.pem")
        for v in (1,2):
            credential(self.go_dir,f"peer-{v}",Ed25519PrivateKey.generate(),Usage.CLIENT_AUTH)
        self.start_second("127.0.0.1:0")

        with socket.socket() as probe:
            probe.bind(("127.0.0.1",0))
            port=probe.getsockname()[1]
        ingress = socketserver.ThreadingTCPServer(("127.0.0.1",0),PassThrough)
        ingress.daemon_threads = True
        ingress.target = ("127.0.0.1",port)
        t = threading.Thread(target=ingress.serve_forever, kwargs={"poll_interval":0.02})
        t.start()
        self.addCleanup(ingress.server_close)
        self.addCleanup(t.join,3)
        self.addCleanup(ingress.shutdown)
        hostname = "cypher-release.test" if os.environ.get("CYPHER_DISPOSABLE_MACHINE") else "127.0.0.1"
        self.address=f"https://{hostname}:{ingress.server_address[1]}/cypher"
        self.key=Ed25519PrivateKey.generate()
        self.clients={}
        self.make_identity_files(1,self.key)
        self.database=self.dir/"owner.sqlite"
        self.init_command = ["python3", self.installed/"runtime/initialize.py", "--name", "Kit", "--description",
                             "Writer", "--endpoint", self.address, "--database", self.database]
        if self.native:self.init_command=[self.gateway,"-storage-admin","initialize","-name","Kit","-description","Writer","-endpoint",self.address,"-database",self.database]
        self.key_env = {**os.environ, "CREDENTIALS_DIRECTORY":str(self.keys_dir)}
        created = subprocess.run(self.init_command, env=self.key_env, cwd=self.dir, check=True, capture_output=True)
        self.identity = json.loads(created.stdout)
        self.store=open_installation(self.database,self.identity["id"],self.keys_dir)
        self.addCleanup(self.store.db.close)
        self.uds=self.dir/"cypher.sock"
        if not self.native:self.start_backend()
        self.good={"scope":"contacts.manage notes.write messages.write identity.read profiles.write messages.read contacts.read notes.read"}
        self.sdk_trust=self.dir/"sdk-roots.pem"
        self.sdk_trust.write_bytes(service.read_bytes()+self.go_service.read_bytes())
        self.write_local_grant(self.good["scope"].split())
        config={"Listen":f"127.0.0.1:{port}","Socket":str(self.uds),"Owner":{
            "Mode":"local-bearer","Subject":"kit-owner","Resource":self.address}}
        path=self.dir/"config.json"
        path.write_bytes(encode(config))
        self.gateway_args=[self.gateway,"-config",path]
        self.gateway_env={"CREDENTIALS_DIRECTORY":str(self.edge_dir),"SSL_CERT_FILE":str(self.sdk_trust)}
        self.start_gateway()

    def write_local_grant(self, scopes):
        # Synthetic, explicitly pre-authorized owner fixture. No remote issuer.
        private_write(self.edge_dir/"owner-token-grant",encode({"resource":self.address,"subject":"kit-owner",
            "sha256":hashlib.sha256(self.token.encode()).hexdigest(),"expires_at":int(time.time())+900,"scopes":list(scopes)}))

    def change_local_scopes(self, scopes):
        stop(self.gateway_process)
        self.write_local_grant(scopes)
        self.start_gateway(expected=200 if "identity.read" in scopes else 403)

    def rotate_local_grant(self, scopes):
        previous=self.token
        self.token=secrets.token_urlsafe(32)
        self.change_local_scopes(scopes)
        return previous

    def prepare_native(self):
        # Native release owns a single process per installation. The test
        # supervisor supplies exactly the same separate credential names.
        if self.edge_dir!=self.keys_dir:
            for name in ("tls.crt","tls.key","owner-oauth-key","owner-token-grant"):
                f=self.edge_dir/name
                if f.exists(): private_write(self.keys_dir/name,f.read_bytes())
        trust=self.dir/"native-trust.pem"
        trust.write_bytes(self.sdk_trust.read_bytes()+self.service.read_bytes()+self.go_service.read_bytes())
        config=Path(self.gateway_args[-1]);settings=json.loads(config.read_bytes())
        settings.pop("Socket",None);settings.update(Database=str(self.database),OwnerID=self.identity["id"])
        config.write_bytes(encode(settings))
        self.gateway_env.update(CREDENTIALS_DIRECTORY=str(self.keys_dir),SSL_CERT_FILE=str(trust),
            CYPHER_PRIVATE_PEERS=json.dumps({self.go_address:["127.0.0.1"],**getattr(self,"extra_peers",{})}))
        for name,value in getattr(self,"book_env",{}).items():
            if name!="SSL_CERT_FILE":self.gateway_env[name]=value

    def start_gateway(self, expected=200):
        if self.native:
            if getattr(self,"gateway_process",None) and self.gateway_process.poll() is None:return
            self.prepare_native()
        self.gateway_process=self.start(self.gateway_args,env=self.gateway_env)
        if self.native:self.backend=self.gateway_process
        self.await_ready(self.gateway_process,lambda: self.http(self.address,"owner/identity",{},owner=True)[0]==expected)

    def start_backend(self):
        if self.native:
            self.start_gateway();return
        self.backend=self.start(["python3",self.installed/"runtime/local_backend.py","--socket",self.uds,
                                 "--database",self.database,"--owner="+self.identity["id"]],
                                env={"CREDENTIALS_DIRECTORY":str(self.keys_dir),"SSL_CERT_FILE":str(self.go_service),
                                     "CYPHER_PRIVATE_PEERS":json.dumps({self.go_address:["127.0.0.1"],**getattr(self,"extra_peers",{})}), **getattr(self,"book_env",{})})
        self.await_ready(self.backend,self.uds.exists)

    def make_identity_files(self,version,key):
        cert,secret=credential(self.dir,f"kit-{version}",key,Usage.CLIENT_AUTH)
        der=x509.load_pem_x509_certificate(cert.read_bytes()).public_bytes(serialization.Encoding.DER)
        private_write(self.keys_dir/f"identity-{version}.key",secret.read_bytes())
        private_write(self.keys_dir/f"identity-{version}.der",der)
        self.clients[version]=(cert,secret)
        return der

    def start_second(self,bind):
        self.go=self.start([self.second,self.go_dir,bind,ROOT/"protocol/v1/wire.schema.json"],stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True)
        self.go_id=self.read_second()
        self.go_address=self.go_id["endpoint"]

    def read_second(self):
        if not select.select([self.go.stdout],[],[],7)[0]:
            self.fail("independent peer timed out")
        line=self.go.stdout.readline()
        self.assertTrue(line,"independent peer exited")
        return json.loads(line)

    def op(self,op,data=None,success=True):
        self.go.stdin.write(json.dumps({"op":op,"data":data or {}})+"\n")
        self.go.stdin.flush()
        reply=self.read_second()
        self.assertEqual("error" not in reply,success,(op,reply))
        return reply

    def await_ready(self,proc,condition):
        deadline=time.monotonic()+5
        while time.monotonic()<deadline:
            if proc.poll() is not None:
                self.fail("child exited during startup")
            try:
                if condition(): return
            except OSError:
                pass
            time.sleep(0.025)
        self.fail("service startup timed out")

    def http(self,base,route,body,*,owner=False,client=None,headers=None):
        dest=urlsplit(base)
        trust=self.go_service if base==self.go_address else self.service
        context=ssl.create_default_context(cafile=str(trust))
        context.minimum_version=ssl.TLSVersion.TLSv1_3
        if client:
            context.set_alpn_protocols(["cypher-peer/1", "http/1.1"])
            context.load_cert_chain(*client)
        conn=http.client.HTTPSConnection(dest.hostname,dest.port,context=context,timeout=4)
        request_headers={"Content-Type":"application/json"}
        if owner: request_headers["Authorization"]="Bearer "+self.token
        request_headers.update(headers or {})
        try:
            conn.request("POST",dest.path+"/v1/"+route,encode(body),request_headers)
            res=conn.getresponse()
            raw=res.read()
            return res.status,json.loads(raw) if res.status==200 else None
        finally:
            conn.close()

    def owner(self,op,data=None):
        status,reply=self.http(self.address,"owner/"+op,data or {},owner=True)
        self.assertEqual(status,200,op)
        return reply

    def to_go(self,op,m,client=None):
        status,reply=self.http(self.go_address,op,m,client=client)
        self.assertEqual(status,200,op)
        return reply

    def rpc(self, method, params, *, token=True, origin=None, notify=False):
        dest = urlsplit(self.address)
        session = http.client.HTTPSConnection(dest.hostname,dest.port,timeout=6,
                                              context=ssl.create_default_context(cafile=str(self.service)))
        headers={"Content-Type":"application/json","Accept":"application/json, text/event-stream"}
        if method != "initialize":
            headers["MCP-Protocol-Version"]="2025-11-25"
        if token:
            headers["Authorization"]="Bearer "+self.token
        if origin:
            headers["Origin"]=origin
        envelope={"jsonrpc":"2.0","method":method,"params":params}
        if not notify:
            envelope["id"]=7
        try:
            session.request("POST",dest.path,encode(envelope),headers)
            reply=session.getresponse()
            data=reply.read()
            return reply.status,json.loads(data) if data and reply.status==200 else None
        finally:
            session.close()

    def call(self, name, arguments=None):
        status, rpc = self.rpc("tools/call",{"name":"cypher_"+name,"arguments":arguments or {}})
        self.assertEqual(status,200,name)
        self.assertNotIn("error",rpc)
        self.assertFalse(rpc["result"].get("isError"),rpc["result"])
        return json.loads(rpc["result"]["content"][0]["text"])

    def start_book_peer(self, extra_scopes=()):
        # Separate packaged installation, identity/keys/SQLite, and an explicit local owner grant.
        folder=self.dir/"book-peer"; folder.mkdir(mode=0o700)
        keys=folder/"keys"; keys.mkdir(mode=0o700)
        edge=folder/"edge"; edge.mkdir(mode=0o700)
        if self.native:edge=keys
        for name in ("tls.crt","tls.key"): private_write(edge/name,(self.edge_dir/name).read_bytes())
        key=Ed25519PrivateKey.generate(); cert,secret=credential(folder,"peer",key,Usage.CLIENT_AUTH)
        private_write(keys/"identity-1.key",secret.read_bytes())
        private_write(keys/storage.KEY_NAME,os.urandom(32))
        private_write(keys/"identity-1.der",x509.load_pem_x509_certificate(cert.read_bytes()).public_bytes(serialization.Encoding.DER))
        with socket.socket() as probe:
            probe.bind(("127.0.0.1",0)); port=probe.getsockname()[1]
        address=f"https://cypher-release.test:{port}/cypher" if os.environ.get("CYPHER_DISPOSABLE_MACHINE") else f"https://127.0.0.1:{port}/cypher"
        db=folder/"owner.sqlite"; uds=folder/"backend.sock"
        init=[self.gateway,"-storage-admin","initialize","-database",db,"-endpoint",address,"-name","Bea","-description","Reader"] if self.native else ["python3",self.installed/"runtime/initialize.py","--database",db,"--endpoint",address,"--name","Bea","--description","Reader"]
        identity=json.loads(subprocess.run(init,env={**os.environ,"CREDENTIALS_DIRECTORY":str(keys)},capture_output=True,check=True).stdout)
        peer_env={"CREDENTIALS_DIRECTORY":str(keys),"SSL_CERT_FILE":str(self.service),"CYPHER_PRIVATE_PEERS":json.dumps({self.address:["127.0.0.1"]})}
        backend=None if self.native else self.start(["python3",self.installed/"runtime/local_backend.py","--database",db,"--owner",identity["id"],"--socket",uds],env=peer_env)
        token=secrets.token_urlsafe(32); scopes=self.good["scope"].split()+["messages.manage","references.read","references.manage","references.share"]+list(extra_scopes)
        private_write(edge/"owner-token-grant",encode({"resource":address,"subject":"bea-owner","sha256":hashlib.sha256(token.encode()).hexdigest(),"expires_at":int(time.time())+900,"scopes":scopes}))
        conf=folder/"config.json";settings={"Listen":f"127.0.0.1:{port}","Socket":str(uds),"Owner":{"Mode":"local-bearer","Resource":address,"Subject":"bea-owner"}}
        if self.native:settings.pop("Socket");settings.update(Database=str(db),OwnerID=identity["id"])
        conf.write_bytes(encode(settings))
        process=self.start([self.gateway,"-config",conf],env=peer_env if self.native else {"CREDENTIALS_DIRECTORY":str(edge)})
        if self.native:backend=process
        self.await_ready(process,lambda:self.http(address,"owner/identity",{},headers={"Authorization":"Bearer "+token})[0]==200)
        self.book_peer = dict(folder=folder, keys=keys, edge=edge, db=db, uds=uds, conf=conf, backend=backend, gateway=process, scopes=scopes)
        return address,token,identity

    def peer_call(self,address,token,name,data=None):
        old=(self.address,self.token)
        try:
            self.address,self.token=address,token
            return self.call(name,data)
        finally:
            self.address,self.token=old

    def test_agent_native_qr_exchange(self):
        """Real MCP image content, local scan preview, then separate mutual consent."""
        address, token, identity = self.start_book_peer()
        other = lambda name, data=None: self.peer_call(address, token, name, data)
        trust = self.dir/"qr-trust.pem"
        trust.write_bytes(self.service.read_bytes()+self.go_service.read_bytes())
        self.extra_peers = {address: ["127.0.0.1"]}
        self.book_env = {"SSL_CERT_FILE": str(trust)}
        stop(self.backend); self.start_backend()
        listing = self.rpc("tools/list", {})[1]["result"]["tools"]
        self.assertIn("cypher_offer_qr", [tool["name"] for tool in listing])
        self.assertIn("cypher_decode_invitation", [tool["name"] for tool in listing])
        def offer_image():
            status, rpc = self.rpc("tools/call", {"name": "cypher_offer_qr", "arguments": {}})
            self.assertEqual(status, 200)
            self.assertFalse(rpc["result"].get("isError"))
            content = rpc["result"]["content"]
            self.assertEqual([item["type"] for item in content], ["image", "text"])
            self.assertEqual(content[0]["mimeType"], "image/png")
            raw = base64.b64decode(content[0]["data"], validate=True)
            self.assertEqual(raw[:8], b"\x89PNG\r\n\x1a\n")
            self.assertEqual(int.from_bytes(raw[16:20],"big"), 975)
            self.assertEqual(int.from_bytes(raw[20:24],"big"), 2000)
            packet = json.loads(content[1]["text"])
            self.assertEqual(packet["invitation"]["expires_at"] - packet["invitation"]["created_at"], 3600)
            return packet, content[1]["text"], raw

        def reference_for(packet):
            return self.address.rstrip("/")+"/v1/invite#"+packet["invitation"]["token"]

        def unavailable(reference):
            old=(self.address,self.token);self.address,self.token=address,token
            try:
                status,rpc=self.rpc("tools/call",{"name":"cypher_decode_invitation","arguments":{"code":reference}})
                self.assertEqual(status,200)
                self.assertTrue(rpc["result"]["isError"])
            finally:self.address,self.token=old

        def resize_card(card,width):
            height=round(width*2000/975)
            encoded=base64.b64encode(card).decode()
            svg=f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 975 2000"><image width="975" height="2000" href="data:image/png;base64,{encoded}"/></svg>'
            return subprocess.run(["rsvg-convert","--format=png"],input=svg.encode(),capture_output=True,check=True).stdout

        offer,fallback,card=offer_image()
        rid=offer["invitation"]["id"]
        reference=reference_for(offer)
        self.assertEqual(offer["invitation"]["expires_at"]-offer["invitation"]["created_at"],3600)
        self.assertEqual(other("contacts")["items"],[])
        # An ordinary GET/link preview sends no fragment and cannot redeem.
        dest=urlsplit(self.address)
        conn=http.client.HTTPSConnection(dest.hostname,dest.port,context=ssl.create_default_context(cafile=str(self.service)),timeout=4)
        try:
            conn.request("GET",dest.path.rstrip("/")+"/v1/invite")
            response=conn.getresponse();response.read()
            self.assertEqual(response.status,405)
        finally:conn.close()
        variants={"01-consumed-card-original.png":card}
        has_rasterizer=bool(shutil.which("rsvg-convert"))
        if has_rasterizer:
            for width,label in [(768,"desktop"),(780,"desktop-aligned"),(390,"mobile")]:
                variants[f"02-consumed-card-{label}-{width}.png"]=resize_card(card,width)
        elif os.environ.get("CYPHER_QR_CAPTURE_DIR"):
            self.fail("rsvg-convert required for explicit visual acceptance")

        # Redeem the representative card once at phone width; preview does not
        # create a relationship. The JSON and previous CY1 format remain local.
        preview=variants.get("02-consumed-card-mobile-390.png",card)
        result=other("decode_invitation",{"image_base64":base64.b64encode(preview).decode()})
        self.assertEqual(result,{"state":"review_required","offer":offer})
        print("One-time HTTPS reference resolved to exact signed offer",flush=True)
        unavailable(reference)
        self.assertEqual(other("contacts")["items"],[])
        self.assertEqual(self.call("invitations")["items"][0]["stage"],"issued")
        self.assertEqual(other("decode_invitation",{"code":fallback}),result)
        independent_code="CY1."+base64.urlsafe_b64encode(zlib.compress(fallback.encode())).decode().rstrip("=")
        self.assertEqual(other("decode_invitation",{"code":independent_code}),result)
        if shutil.which("qrencode"):
            independent_png=subprocess.run(["qrencode","-l","M","-m","4","-s","5","-t","PNG","-o","-"],input=independent_code.encode(),capture_output=True,check=True).stdout
            self.assertEqual(other("decode_invitation",{"image_base64":base64.b64encode(independent_png).decode()}),result)
            print("Independently encoded QR accepted; CY1 unchanged",flush=True)

        # Distinct fresh references prove the actual native decode path at
        # every width without weakening single-redemption semantics.
        for width,label in [(0,"original"),(768,"desktop"),(780,"desktop-aligned"),(390,"mobile")]:
            if width and not has_rasterizer:continue
            fresh,_,fresh_card=offer_image()
            self.assertNotEqual(fresh["invitation"]["id"],rid)
            image=resize_card(fresh_card,width) if width else fresh_card
            self.assertEqual(other("decode_invitation",{"image_base64":base64.b64encode(image).decode()}),{"state":"review_required","offer":fresh})
            print(f"Fresh short reference scanned and redeemed at {width or 975}x{round(width*2000/975) if width else 2000} ({label})",flush=True)
            self.call("cancel_invitation",{"relationship_id":fresh["invitation"]["id"]})

        # Independently implement the fixed peer POST contract without any
        # owner bearer, peer certificate or front-end.
        direct,_,_=offer_image()
        self.assertEqual(self.http(self.address,"invite",{"token":direct["invitation"]["token"]}), (200,direct))
        self.assertNotEqual(self.http(self.address,"invite",{"token":direct["invitation"]["token"]})[0],200)
        self.call("cancel_invitation",{"relationship_id":direct["invitation"]["id"]})
        cancelled,_,_=offer_image()
        self.call("cancel_invitation",{"relationship_id":cancelled["invitation"]["id"]})
        unavailable(reference_for(cancelled))
        expired=issue_reference(self.store,self.key,(self.keys_dir/"identity-1.der").read_bytes(),int(time.time())-3600)
        unavailable(reference_for(expired))
        unavailable_text=encode(expired).decode()
        unavailable(unavailable_text)

        # Redemption is durable across restart, existing signed fallback still
        # works, and no contacts exist until consent to claim.
        stop(self.backend);self.start_backend()
        unavailable(reference)
        self.assertEqual(other("decode_invitation",{"code":fallback}),result)
        self.assertEqual(other("contacts")["items"],[])
        self.assertEqual(other("claim",{"offer":result["offer"]})["state"],"claimed")
        self.assertEqual(self.call("claimant",{"relationship_id":rid}),identity)
        self.assertEqual(self.call("contacts",{"status":"active"})["items"], [])
        self.call("approve",{"relationship_id":rid,"claimant":identity})
        self.call("register",{"relationship_id":rid})
        other("register",{"relationship_id":rid})
        self.assertEqual(self.call("contacts",{"status":"active"})["items"][0]["id"],rid)
        self.assertEqual(other("contacts",{"status":"active"})["items"][0]["id"],rid)
        unavailable(reference)
        outgoing=self.call("send",{"relationship_id":rid,"body":"Synthetic introduction complete"})
        self.call("deliver",{"message_id":outgoing["id"]})
        self.assertEqual(other("messages",{"direction":"inbound"})["items"][0]["message"]["body"],"Synthetic introduction complete")

        # QR tools do not appear in or execute under a read-only agent grant.
        self.change_local_scopes(["identity.read"])
        names=[tool["name"] for tool in self.rpc("tools/list",{})[1]["result"]["tools"]]
        self.assertNotIn("cypher_offer_qr",names)
        self.assertNotIn("cypher_decode_invitation",names)
        self.assertEqual(self.rpc("tools/call",{"name":"cypher_offer_qr","arguments":{}})[0],403)
        # Save only the already-consumed synthetic invitation in the explicit
        # offline capture directory. Never capture a usable invitation.
        capture=os.environ.get("CYPHER_QR_CAPTURE_DIR")
        if capture:
            self.assertTrue(os.environ.get("CYPHER_DISPOSABLE_MACHINE"))
            for name,raw in variants.items():
                private_write(Path(capture)/name,raw)

    def test_agent_setup_fresh(self):
        if not self.setup_supported:self.skipTest("automated native setup")
        # Fresh isolated preparations for the standard and explicit legacy modes.
        for mode in ("local-bearer","embedded-oauth","brick-house-oauth"):
            folder=self.dir/("setup-"+mode);folder.mkdir(mode=0o700)
            keys=folder/"credentials";keys.mkdir(mode=0o700)
            for name in ("tls.crt","tls.key"):private_write(keys/name,(self.edge_dir/name).read_bytes())
            key=Ed25519PrivateKey.generate();cert,pem=credential(folder,"peer",key,Usage.CLIENT_AUTH)
            private_write(keys/"identity-1.key",pem.read_bytes());private_write(keys/"identity-1.der",x509.load_pem_x509_certificate(cert.read_bytes()).public_bytes(serialization.Encoding.DER))
            private_write(keys/storage.KEY_NAME,os.urandom(32))
            with socket.socket() as probe:probe.bind(("127.0.0.1",0));port=probe.getsockname()[1]
            host="cypher-release.test" if os.environ.get("CYPHER_DISPOSABLE_MACHINE") else "127.0.0.1"
            origin=f"https://{host}:{port}";address=origin+"/cypher";state=folder/"state"
            owner={"Mode":mode,"Resource":address,"Subject":"synthetic-setup-owner"}
            m={"state_dir":str(state),"listen":f"127.0.0.1:{port}","name":"Setup review","description":"Synthetic","owner":owner}
            token=secrets.token_urlsafe(32)
            if mode=="local-bearer":
                private_write(keys/"owner-token-grant",encode({"resource":address,"subject":owner["Subject"],"sha256":hashlib.sha256(token.encode()).hexdigest(),"expires_at":int(time.time())+900,"scopes":["identity.read"]}))
            elif mode=="embedded-oauth":
                private_write(keys/"owner-oauth-key",os.urandom(32))
                m["client"]={"id":"synthetic-agent","redirect_uris":["http://127.0.0.1:17897/callback"],"scopes":["identity.read"]}
                m["bootstrap_file"]=str(folder/"bootstrap")
            else:
                owner.pop("Mode")  # Verify the standard default without live issuer traffic.
                owner.update(ClientID="synthetic-app",ReaderID="synthetic-reader",
                             RedirectURI="https://client.example.invalid/callback",Scopes=["identity.read"])
                private_write(keys/"brick-house-reader-secret",secrets.token_urlsafe(32).encode())
            manifest=folder/"approved.json";private_write(manifest,encode(m))
            env={**os.environ,"CREDENTIALS_DIRECTORY":str(keys)}
            # A fresh implicit mode must never silently use a pre-authorized fixture grant.
            if mode=="local-bearer":
                default=dict(m,owner={k:v for k,v in owner.items() if k!="Mode"})
                rejected=folder/"unsupported.json";private_write(rejected,encode(default))
                self.assertNotEqual(subprocess.run([self.gateway,"-setup",rejected],env=env,capture_output=True).returncode,0)
                self.assertFalse(state.exists())
                external=dict(m,owner={**owner,"Mode":"oauth","Issuer":origin,"Introspection":origin+"/introspect","ClientID":"not-a-local-authority"})
                private_write(rejected,encode(external))
                self.assertNotEqual(subprocess.run([self.gateway,"-setup",rejected],env=env,capture_output=True).returncode,0)
                self.assertFalse(state.exists())
            began=time.monotonic()
            proc=subprocess.run([self.gateway,"-setup",manifest],env=env,capture_output=True,check=True)
            result=json.loads(proc.stdout);self.assertEqual(result["state"],"prepared")
            self.assertEqual(result["owner_consent_required"],mode!="local-bearer")
            self.assertFalse((state/"owner.sqlite").read_bytes().startswith(storage.SQLITE_HEADER))
            if mode=="embedded-oauth":
                config=json.loads(Path(result["config"]).read_bytes())
                self.assertEqual(config["Owner"]["Mode"],"embedded-oauth")
                self.assertEqual(config["Owner"]["Issuer"],origin)
                secret=(folder/"bootstrap").read_bytes();self.assertGreater(len(secret),30)
                self.assertNotIn(secret,proc.stdout);self.assertNotIn(secret,(state/"auth/owner-auth.sqlite").read_bytes())
                self.assertEqual((folder/"bootstrap").stat().st_mode&0o777,0o600)
                (folder/"bootstrap").unlink() # synthetic test cleanup, secret never logged
            if mode=="brick-house-oauth":
                config=json.loads(Path(result["config"]).read_bytes())
                self.assertEqual(config["Owner"]["Mode"],mode)
                self.assertEqual(config["Owner"]["Issuer"],"https://auth.brickhouse.network")
                self.assertEqual(config["Owner"]["Introspection"],"https://auth.brickhouse.network/introspect")
                self.assertNotIn("AuthDatabase",config)
            old=(state/"owner.sqlite").read_bytes()
            self.assertNotEqual(subprocess.run([self.gateway,"-setup",manifest],env=env,capture_output=True).returncode,0)
            self.assertEqual((state/"owner.sqlite").read_bytes(),old)
            if self.strict_private_peer_policy:
                malformed=subprocess.run([self.gateway,"-config",result["config"]],env={**env,"CYPHER_PRIVATE_PEERS":json.dumps({address:"127.0.0.1"})},capture_output=True,timeout=5)
                self.assertNotEqual(malformed.returncode,0)
                self.assertIn(b"arrays of IP literals",malformed.stderr)
                self.assertEqual((state/"owner.sqlite").read_bytes(),old)
            gw=self.start([self.gateway,"-config",result["config"]],env=env)
            if mode=="local-bearer":
                self.await_ready(gw,lambda:self.http(address,"owner/identity",{},headers={"Authorization":"Bearer "+token})[0]==200)
                self.assertEqual(self.peer_call(address,token,"identity"),result["identity"])
            else:
                # Missing authorization is challenged without reaching a live issuer.
                self.await_ready(gw,lambda:self.http(address,"owner/identity",{})[0]==401)
            self.assertEqual(self.call("identity"),self.identity) # unrelated existing owner intact
            print(f"Fresh {mode} automated preparation and service smoke: {time.monotonic()-began:.3f}s (synthetic, no human time)",flush=True)

    def test_native_local_presentation(self):
        if not self.native:self.skipTest("native presentation configuration")
        # Real packaged gateway; local configured artwork/palette only.
        address,token,identity=self.start_book_peer()
        other=lambda name,data=None:self.peer_call(address,token,name,data)
        self.extra_peers={address:["127.0.0.1"]}
        style=self.dir/"style";style.mkdir(mode=0o700)
        art=self.installed/"presentation"
        # Produce an editable local example without external image generation.
        for name in ("card","welcome"):
            src=(art/(name+".svg")).read_text().replace("#1b211a","#152821").replace("#3c3028","#39261f")
            src=src.replace('font-family="Bitstream Charter, Georgia, serif"','font-family="Ubuntu Sans"')
            shutil.copyfile(art/(name+".png"),style/(name+"-default.png"))
            subprocess.run(["rsvg-convert","-o",style/(name+".png")],input=src.encode(),check=True)
        settings={"invite_artwork":"card.png","welcome_artwork":"welcome.png",
                  "qr_palette":{"paper":"#FFFFFF","ink":"#152821","accent":"#39261F"}}
        style_file=style/"style.json";private_write(style_file,encode(settings))
        config=Path(self.gateway_args[-1]);conf=json.loads(config.read_bytes());conf["Presentation"]=str(style_file)
        config.write_bytes(encode(conf));stop(self.gateway_process);self.start_gateway()
        status,result=self.rpc("tools/call",{"name":"cypher_offer_qr","arguments":{}})
        self.assertEqual(status,200);content=result["result"]["content"]
        self.assertEqual([x["type"] for x in content],["image","text"])
        image=base64.b64decode(content[0]["data"]);offer=json.loads(content[1]["text"])
        variants={"custom-consumed-original.png":image}
        for width,label in [(390,"mobile"),(768,"desktop")]:
            encoded=base64.b64encode(image).decode();height=round(width*2000/975)
            svg=f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 975 2000"><image width="975" height="2000" href="data:image/png;base64,{encoded}"/></svg>'
            variants[f"custom-consumed-{label}-{width}.png"]=subprocess.run(["rsvg-convert"],input=svg.encode(),capture_output=True,check=True).stdout
        preview=other("decode_invitation",{"image_base64":base64.b64encode(variants["custom-consumed-mobile-390.png"]).decode()})
        self.assertEqual(preview,{"state":"review_required","offer":offer})
        self.assertEqual(other("contacts")["items"],[])
        rid=offer["invitation"]["id"];other("claim",{"offer":offer});self.call("approve",{"relationship_id":rid,"claimant":identity})
        self.call("register",{"relationship_id":rid});other("register",{"relationship_id":rid})
        self.assertEqual(other("contacts",{"status":"active"})["items"][0]["id"],rid)
        default_welcome=subprocess.check_output([self.gateway,"-welcome"])
        custom_welcome=subprocess.check_output([self.gateway,"-welcome","-style",style_file])
        self.assertEqual(default_welcome,(art/"welcome.png").read_bytes())
        self.assertEqual(custom_welcome,(style/"welcome.png").read_bytes());self.assertNotEqual(custom_welcome,default_welcome)
        # Invalid palette refuses override, with no changes to core/auth.
        failed=dict(settings,qr_palette={"paper":"#FFFFFF","ink":"#AAAAAA","accent":"#CCCCCC"})
        bad=style/"invalid.json";private_write(bad,encode(failed))
        self.assertNotEqual(subprocess.run([self.gateway,"-welcome","-style",bad],capture_output=True).returncode,0)
        capture=os.environ.get("CYPHER_QR_CAPTURE_DIR")
        if capture:
            self.assertTrue(os.environ.get("CYPHER_DISPOSABLE_MACHINE"))
            for name,data in variants.items():private_write(Path(capture)/name,data)
            private_write(Path(capture)/"default-welcome.png",default_welcome)
            private_write(Path(capture)/"custom-welcome.png",custom_welcome)
            # Only relative art names and nonsecret palette; no credentials.
            private_write(Path(capture)/"style.example.json",encode(settings))
        print("Custom local artwork, typography, safe palette, consumed mobile scan and both welcome templates passed",flush=True)

    def test_black_book_management_and_references(self):
        self.change_local_scopes(self.good["scope"].split()+["messages.manage","references.read","references.manage","references.share"])
        address,token,identity=self.start_book_peer()
        other=lambda name,data=None:self.peer_call(address,token,name,data)
        media=self.dir/"resources"; media.mkdir(mode=0o700)
        raw=base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aU0cAAAAASUVORK5CYII=")
        private_write(media/"synthetic.png",raw)
        trust=self.dir/"peer-trust.pem"; trust.write_bytes(self.service.read_bytes()+self.go_service.read_bytes())
        self.extra_peers={address:["127.0.0.1"]}; self.book_env={"SSL_CERT_FILE":str(trust),"CYPHER_RESOURCE_DIR":str(media)}
        stop(self.backend); self.start_backend()
        first=self.call("offer"); rid=first["invitation"]["id"]
        self.assertEqual(other("claim",{"offer":first})["state"],"claimed")
        self.assertEqual(self.call("claimant",{"relationship_id":rid}),identity)
        self.assertEqual(self.call("cancel_invitation",{"relationship_id":rid})["state"],"cancelled")
        self.assertEqual(other("cancel_invitation",{"relationship_id":rid})["state"],"abandoned")
        self.assertEqual(self.call("invitations")["items"][0]["stage"],"cancelled")
        offer=self.call("offer"); rid=offer["invitation"]["id"]
        other("claim",{"offer":offer}); self.call("approve",{"relationship_id":rid,"claimant":self.call("claimant",{"relationship_id":rid})})
        self.call("register",{"relationship_id":rid}); other("register",{"relationship_id":rid})
        self.assertEqual(self.call("contacts",{"q":"Bea","status":"active"})["items"][0]["id"],rid)
        self.call("contact_label",{"relationship_id":rid,"label":"Reading friend"})
        self.assertEqual(self.call("contacts",{"q":"reading"})["items"][0]["label"],"Reading friend")
        self.assertEqual(other("contacts",{"status":"active"})["items"][0]["label"],"Kit")
        self.call("note",{"relationship_id":rid,"text":"Private synthetic note"})
        self.assertEqual(other("read_note",{"relationship_id":rid})["text"],"")
        outgoing=self.call("send",{"relationship_id":rid,"body":"Evening reading"})
        self.assertEqual(self.call("messages",{"delivery_state":"queued"})["items"][0]["message"]["id"],outgoing["id"])
        self.call("deliver",{"message_id":outgoing["id"]})
        incoming=other("send",{"relationship_id":rid,"body":"Bring a book"}); other("deliver",{"message_id":incoming["id"]})
        first_page=self.call("messages",{"relationship_id":rid,"limit":1}); self.assertEqual(first_page["items"][0]["direction"],"outbound")
        self.assertEqual(self.call("messages",{"relationship_id":rid,"after":first_page["next"],"limit":1})["items"][0]["message"]["id"],incoming["id"])
        self.assertEqual(self.call("messages",{"q":"BOOK","read_state":"unread"})["items"][0]["message"]["id"],incoming["id"])
        self.call("message_state",{"message_id":incoming["id"],"action":"read"}); self.assertEqual(self.call("messages",{"read_state":"unread"})["items"],[])
        self.call("message_state",{"message_id":incoming["id"],"action":"unread"});self.call("message_state",{"message_id":incoming["id"],"action":"archive"})
        self.assertEqual(self.call("messages",{"direction":"inbound"})["items"],[])
        stop(self.backend);self.start_backend()
        self.assertEqual(self.call("messages",{"archive_state":"archived"})["items"][0]["message"]["id"],incoming["id"])
        self.call("message_state",{"message_id":incoming["id"],"action":"unarchive"})
        registered=self.call("resource_add",{"filename":"synthetic.png","label":"Sample image","media_type":"image/png"})
        message=self.call("share_reference",{"relationship_id":rid,"resource_id":registered["id"],"body":"A picture for you"})
        self.call("deliver",{"message_id":message["id"]})
        content=other("open_reference",{"message_id":message["id"]}); self.assertEqual(base64.urlsafe_b64decode(content["content"]+"="*(-len(content["content"])%4)),raw)
        self.call("revoke_reference",{"reference_id":message["reference"]["id"]})
        old=(self.address,self.token); self.address,self.token=address,token
        try:
            status,result=self.rpc("tools/call",{"name":"cypher_open_reference","arguments":{"message_id":message["id"]}})
            self.assertEqual(status,200); self.assertTrue(result["result"]["isError"])
        finally:self.address,self.token=old
        self.assertTrue(other("messages",{"q":"Sample image"})["items"])
        self.change_local_scopes(["messages.read"])
        listing=self.rpc("tools/list",{})[1]["result"]["tools"]
        self.assertIn("cypher_messages",[tool["name"] for tool in listing]);self.assertNotIn("cypher_message_state",[tool["name"] for tool in listing])
        self.assertEqual(self.rpc("tools/call",{"name":"cypher_message_state","arguments":{"message_id":incoming["id"],"action":"read"}})[0],403)

    def test_owner_event_stream_reconnect(self):
        contract = json.loads((self.installed/"protocol/v1/install.json").read_bytes())
        if not self.native or "owner_events" not in contract["mcp"]:
            self.skipTest("candidate predates native owner events")

        def subscribe(address, token=None, cursor=None, origin=None):
            dest = urlsplit(address)
            context = ssl.create_default_context(cafile=str(self.service))
            context.minimum_version = ssl.TLSVersion.TLSv1_3
            conn = http.client.HTTPSConnection(dest.hostname, dest.port, context=context, timeout=4)
            headers = {"Accept": "text/event-stream"}
            if token is not None:
                headers["Authorization"] = "Bearer "+token
            if cursor is not None:
                headers["Last-Event-ID"] = cursor
            if origin is not None:
                headers["Origin"] = origin
            try:
                conn.request("GET", dest.path+"/v1/owner/events", headers=headers)
                return conn, conn.getresponse()
            except Exception:
                conn.close()
                raise

        def status(address, token=None, cursor=None, origin=None):
            conn, reply = subscribe(address, token, cursor, origin)
            try:
                return reply.status
            finally:
                reply.close()
                conn.close()

        def next_event(reply):
            event = {}
            while True:
                line = reply.readline()
                self.assertTrue(line, "event stream closed before expected event")
                if line == b"\n":
                    if "data" in event:
                        self.assertEqual(event["event"], "cypher")
                        payload = json.loads(event["data"])
                        self.assertEqual(payload["cursor"], event["id"])
                        return payload
                    event = {}
                elif not line.startswith(b":"):
                    key, _, value = line.decode().rstrip("\r\n").partition(": ")
                    event[key] = value

        self.assertEqual(status(self.address), 401)
        self.assertEqual(status(self.address, self.token), 403)
        self.assertEqual(self.rpc("tools/call", {"name":"cypher_events","arguments":{}})[0],403)
        scopes = self.good["scope"].split()+["events.read","references.manage","references.share"]
        self.change_local_scopes(scopes)
        address, token, identity = self.start_book_peer(("events.read",))
        other = lambda name, data=None: self.peer_call(address,token,name,data)
        self.extra_peers = {address:["127.0.0.1"]}
        media = self.dir/"event-resources"; media.mkdir(mode=0o700)
        private_write(media/"example.txt", b"synthetic resource")
        self.book_env = {"CYPHER_RESOURCE_DIR":str(media)}
        stop(self.backend); self.start_backend()
        self.assertEqual(status(address, self.token),401)
        self.assertEqual(status(self.address, token),401)
        self.assertEqual(status(self.address, self.token, origin="https://unrelated.example"),403)
        self.assertEqual(self.call("events")["items"],[])

        offer = self.call("offer"); rid = offer["invitation"]["id"]
        other("claim",{"offer":offer})
        self.call("approve",{"relationship_id":rid,"claimant":identity})
        self.call("register",{"relationship_id":rid}); other("register",{"relationship_id":rid})
        self.call("contact_label",{"relationship_id":rid,"label":"private event label"})
        self.call("contact_label",{"relationship_id":rid,"label":"private event label"})
        self.call("profile",{"relationship_id":rid,"id":secrets.token_urlsafe(24),
                             "base_revision":1,"name":"Shared name","description":"Shared description"})
        self.call("note",{"relationship_id":rid,"text":"private event note"})
        page = self.call("events")
        self.assertEqual([e["type"] for e in page["items"]],
            ["connection.invitation_issued","connection.invitation_claimed","connection.invitation_approved",
             "connection.accepted","contact.changed","profile.changed"])
        foreign = other("events")
        self.assertEqual([e["type"] for e in foreign["items"]],
            ["connection.invitation_received","connection.accepted","profile.changed"])
        self.assertEqual(status(address,token,page["cursor"]),409)
        self.assertEqual(status(self.address,self.token,foreign["cursor"]),409)

        # Subscriber is connected before either message is delivered.
        conn, stream = subscribe(self.address,self.token,page["cursor"])
        self.assertEqual(stream.status,200)
        self.assertEqual(stream.getheader("Content-Type"),"text/event-stream")
        self.assertEqual(stream.getheader("Cache-Control"),"no-store")
        try:
            inbound = other("send",{"relationship_id":rid,"body":"Ordinary synthetic incoming message"})
            other("deliver",{"message_id":inbound["id"]})
            received = next_event(stream)
            self.assertEqual((received["type"],received["message_id"]),("message.received",inbound["id"]))
            self.assertEqual(set(received),{"cursor","type","relationship_id","message_id","recorded_at"})
            # Ordinary retransmission of the exact authenticated peer envelope.
            folder = self.book_peer["folder"]
            retry, ack = self.http(self.address,"messages",inbound,client=(folder/"peer.pem",folder/"peer.key"))
            self.assertEqual((retry,ack["message_id"]),(200,inbound["id"]))
            self.assertEqual(self.call("events",{"after":received["cursor"]})["items"],[])
        finally:
            stream.close()
            conn.close()

        # Commit another inbound message, a receipt and a revocation while disconnected.
        offline = other("send",{"relationship_id":rid,"body":"Message while subscriber is disconnected"})
        other("deliver",{"message_id":offline["id"]})
        outgoing = self.call("send",{"relationship_id":rid,"body":"Ordinary synthetic outgoing message"})
        self.call("deliver",{"message_id":outgoing["id"]})
        self.call("deliver",{"message_id":outgoing["id"]})
        resource = self.call("resource_add",{"filename":"example.txt","label":"Private resource","media_type":"text/plain"})
        shared = self.call("share_reference",{"relationship_id":rid,"resource_id":resource["id"],"body":"Resource reference"})
        self.call("revoke_reference",{"reference_id":shared["reference"]["id"]})
        self.call("revoke_reference",{"reference_id":shared["reference"]["id"]})
        self.call("block",{"relationship_id":rid})
        self.call("block",{"relationship_id":rid})
        stop(self.backend); self.start_backend()
        conn, stream = subscribe(self.address,self.token,received["cursor"])
        try:
            self.assertEqual(stream.status,200)
            replay = [next_event(stream) for _ in range(4)]
            self.assertEqual([e["type"] for e in replay],["message.received","delivery.received","reference.revoked","connection.blocked"])
            self.assertEqual(replay[0]["message_id"],offline["id"])
            self.assertEqual(replay[1]["message_id"],outgoing["id"])
            self.assertEqual(replay[2]["reference_id"],shared["reference"]["id"])
            self.assertEqual(self.call("events",{"after":replay[-1]["cursor"]})["items"],[])
            self.assertEqual(self.call("events",{"after":received["cursor"]})["items"],replay)
        finally:
            stream.close()
            conn.close()
        self.assertEqual([e["type"] for e in other("events",{"after":foreign["cursor"]})["items"]],
                         ["delivery.received","delivery.received","message.received"])
        self.change_local_scopes(["events.read"])
        self.assertEqual(self.rpc("tools/call",{"name":"cypher_inbox","arguments":{}})[0],403)
        self.assertTrue(self.call("events")["items"])
        self.change_local_scopes(["messages.read"])
        self.assertEqual(status(self.address,self.token),403)

    def test_private_peer_requires_host_enrollment(self):
        from outgoing import post_peer
        with self.assertRaises(PermissionError):
            post_peer(self.go_address, "claims", {})

    def test_encrypted_storage_and_portable_identity(self):
        # Two separately owned installations on one synthetic host; ordinary MCP operations only.
        address,token,identity=self.start_book_peer()
        other=lambda name,data=None:self.peer_call(address,token,name,data)
        self.extra_peers={address:["127.0.0.1"]}
        self.book_env={"SSL_CERT_FILE":str(self.sdk_trust)}
        stop(self.backend); self.start_backend()
        self.assertNotEqual(self.identity["id"],identity["id"])
        self.assertEqual(self.http(address,"owner/identity",{},headers={"Authorization":"Bearer "+self.token})[0],401)
        offer=self.call("offer"); rid=offer["invitation"]["id"]
        other("claim",{"offer":offer})
        self.call("approve",{"relationship_id":rid,"claimant":self.call("claimant",{"relationship_id":rid})})
        self.call("register",{"relationship_id":rid});other("register",{"relationship_id":rid})
        markers=("SYNTHETIC-LABEL-6A17","SYNTHETIC-NOTE-6A17","SYNTHETIC-MESSAGE-6A17")
        self.call("contact_label",{"relationship_id":rid,"label":markers[0]})
        self.call("note",{"relationship_id":rid,"text":markers[1]})
        message=self.call("send",{"relationship_id":rid,"body":markers[2]})
        self.call("deliver",{"message_id":message["id"]})
        self.assertEqual(other("messages",{"q":markers[2]})["items"][0]["message"]["id"],message["id"])
        self.assertEqual(other("read_note",{"relationship_id":rid})["text"],"")
        self.assertEqual(self.store.db.execute("PRAGMA temp_store").fetchone()[0],2)
        # Closed database is not plaintext SQLite, and unauthorized SQLite cannot query it.
        stop(self.gateway_process);stop(self.backend);self.store.db.close()
        old_db=self.database; old_bytes=old_db.read_bytes()
        for marker in (*markers,identity["endpoint"],identity["id"]):
            self.assertNotIn(marker.encode(),old_bytes)
        self.assertFalse(old_bytes.startswith(storage.SQLITE_HEADER))
        unkeyed=sqlite3.connect(old_db)
        try:
            with self.assertRaises(sqlite3.DatabaseError):
                unkeyed.execute("SELECT * FROM contacts").fetchall()
        finally: unkeyed.close()
        with self.assertRaises(storage.cipher.DatabaseError):
            storage.connect(old_db,os.urandom(32))
        # Missing key fails startup without touching a valid encrypted file.
        empty=self.dir/"missing-storage";empty.mkdir(mode=0o700)
        if self.native:
            for name in ("tls.crt","tls.key","owner-token-grant"):private_write(empty/name,(self.edge_dir/name).read_bytes())
            missing_cmd=self.gateway_args
        else:missing_cmd=["python3",self.installed/"runtime/local_backend.py","--database",old_db,"--owner",self.identity["id"],"--socket",self.uds]
        missing=subprocess.run(missing_cmd,env={**os.environ,"CREDENTIALS_DIRECTORY":str(empty)},capture_output=True,timeout=5)
        self.assertNotEqual(missing.returncode,0);self.assertEqual(old_db.read_bytes(),old_bytes)
        self.assertFalse(self.uds.exists())

        # Owner-authorized new clone: old path byte-identical, same identity key and contacts.
        old_identity=self.identity.copy()
        old_address=self.address; new_address=old_address+"-moved"
        new_db=self.dir/"moved.sqlite"
        cli=self.checkpoint_cli+["move-endpoint","--source",old_db,
             "--database",new_db,"--owner",self.identity["id"],"--endpoint",new_address]
        moved=subprocess.run(cli,env=self.key_env,capture_output=True,check=True)
        result=json.loads(moved.stdout)
        self.assertEqual(result["identity"],dict(old_identity,endpoint=new_address))
        self.assertEqual(old_db.read_bytes(),old_bytes)
        self.identity=result["identity"];self.database=new_db;self.address=new_address
        # The resource-bound owner grant is separate from stable signing identity.
        old_token=self.token;self.token=secrets.token_urlsafe(32)
        self.write_local_grant(self.good["scope"].split())
        config=Path(self.gateway_args[-1]);settings=json.loads(config.read_bytes());settings["Owner"]["Resource"]=new_address
        config.write_bytes(encode(settings));self.start_backend();self.start_gateway()
        self.assertEqual(self.http(new_address,"owner/identity",{},headers={"Authorization":"Bearer "+old_token})[0],401)
        # Test host policy explicitly allows only the new enrolled disposable endpoint.
        b=self.book_peer;stop(b["backend"])
        peer_env={"CREDENTIALS_DIRECTORY":str(b["keys"]),"SSL_CERT_FILE":str(self.service),"CYPHER_PRIVATE_PEERS":json.dumps({new_address:["127.0.0.1"]})}
        if self.native:
            b["backend"]=b["gateway"]=self.start([self.gateway,"-config",b["conf"]],env=peer_env)
            self.await_ready(b["gateway"],lambda:self.http(address,"owner/identity",{},headers={"Authorization":"Bearer "+token})[0]==200)
        else:
            b["backend"]=self.start(["python3",self.installed/"runtime/local_backend.py","--database",b["db"],"--owner",identity["id"],"--socket",b["uds"]],env=peer_env)
            self.await_ready(b["backend"],b["uds"].exists)
        receipt={"relationship_id":rid,"endpoint_epoch":result["endpoint_epoch"]}
        self.assertEqual(self.call("deliver_endpoint",receipt),receipt)
        self.assertEqual(self.call("deliver_endpoint",receipt),receipt)
        self.assertEqual(self.call("read_note",{"relationship_id":rid})["text"],markers[1])
        self.assertEqual(self.call("contacts",{"q":markers[0]})["items"][0]["id"],rid)
        incoming=other("send",{"relationship_id":rid,"body":"SYNTHETIC-RETURN-AFTER-MOVE"})
        other("deliver",{"message_id":incoming["id"]})
        self.assertEqual(self.call("messages",{"q":"SYNTHETIC-RETURN-AFTER-MOVE"})["items"][0]["message"]["id"],incoming["id"])
        # A fresh preview declined before claim leaves both existing contact lists unchanged.
        contacts_a=self.call("contacts");contacts_b=other("contacts")
        fresh=self.call("offer")
        self.assertEqual(other("decode_invitation",{"code":json.dumps(fresh)})["state"],"review_required")
        self.call("cancel_invitation",{"relationship_id":fresh["invitation"]["id"]})
        self.assertEqual(self.call("contacts"),contacts_a);self.assertEqual(other("contacts"),contacts_b)
        print("Encrypted ordinary contact/label/note/message, missing/wrong key refusal, byte-identical source, signed endpoint move, reciprocal delivery, explicit unclaimed cancellation passed",flush=True)

    def test_mcp_negotiation_discovery_and_scope(self):
        hello={"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"independent-review","version":"1"}}
        self.assertEqual(self.rpc("initialize",hello,token=False)[0],401)
        status,result=self.rpc("initialize",hello)
        self.assertEqual((status,result["result"]["protocolVersion"]),(200,"2025-11-25"))
        self.assertEqual(result["result"]["serverInfo"]["version"],(self.installed/"VERSION").read_text().strip())
        self.assertEqual(self.rpc("notifications/initialized",{},notify=True)[0],202)
        self.change_local_scopes(["identity.read"])
        _, listing=self.rpc("tools/list",{})
        self.assertEqual([tool["name"] for tool in listing["result"]["tools"]],["cypher_identity"])
        self.assertEqual(self.call("identity"),self.identity)
        self.assertEqual(self.rpc("tools/call",{"name":"cypher_offer","arguments":{}})[0],403)
        self.assertEqual(self.rpc("tools/list",{},origin="https://other.invalid")[0],403)
        old=self.rotate_local_grant(["identity.read"])
        current=self.token; self.token=old
        self.assertEqual(self.rpc("tools/list",{})[0],401)
        self.token=current
        self.assertEqual(self.rpc("tools/list",{})[0],200)

    @unittest.skipUnless(os.environ.get("CYPHER_SDK_TEST_CLIENT"), "optional official TypeScript SDK review client")
    def test_independent_mcp_sdk_bearer(self):
        self.change_local_scopes(["identity.read"])
        setup={"url":self.address,"owner":self.identity["id"],"trust":str(self.sdk_trust),"token":self.token}
        check=subprocess.run([os.environ["CYPHER_SDK_TEST_CLIENT"]],input=encode(setup),capture_output=True,timeout=20)
        self.assertEqual(check.returncode,0,check.stderr.decode()[-1500:])
        self.assertEqual(json.loads(check.stdout),{"toolCount":1,"mode":"bearer"})

    def test_standalone_package_inventory(self):
        expected = {
            "bin/cypher-gateway", "README.md", "protocol/v1/wire.schema.json",
            "schema/reference-v1.sql", "schema/key-lifecycle-v1.sql",
            "runtime/initialize.py", "runtime/blackbook.py", "runtime/local_backend.py", "runtime/reference.py",
            "runtime/outgoing.py", "runtime/key_lifecycle.py", "runtime/recovery.py", "runtime/checkpoint.py",
            "runtime/storage.py", "runtime/migrate_storage.py", "runtime/endpoint.py", "storage-requirements.txt",
            "schema/endpoint-migration-v1.sql", "protocol/v1/endpoint-migration-v1.schema.json",
            "protocol/v1/install.json", "schema/inbox-v1.sql", "schema/black-book-v1.sql", "schema/invitation-ref-v1.sql", "protocol/v1/references-v1.schema.json", "protocol/v1/invitation-reference-v1.schema.json", "protocol/v1/black-book.md", "VERSION","RECOVERY.md","THIRD-PARTY.txt",
            "systemd/cypher-backend.service","systemd/cypher-gateway.service",
        }
        if self.native:
            expected.difference_update({"runtime/initialize.py","runtime/blackbook.py","runtime/local_backend.py","runtime/outgoing.py","systemd/cypher-backend.service"})
            expected.update({"schema/invitation-lifetime-v1.sql","runtime/storage_admin.py","presentation/card.svg","presentation/card.png","presentation/welcome.svg","presentation/welcome.png","presentation/style.example.json"})
        if self.setup_supported:expected.add("setup.example.json")
        contract = json.loads((self.installed/"protocol/v1/install.json").read_bytes())
        if "owner_events" in contract["mcp"]:
            expected.add("schema/events-v1.sql")
        if "protocol/v1/brick-house-oauth.md" in contract.get("source_guides", []):
            expected.add("protocol/v1/brick-house-oauth.md")
        if self.separate_admin or self.native_admin:
            expected = {name for name in expected if not name.startswith("runtime/") and name != "storage-requirements.txt"}
        self.assertCountEqual(self.members, [(name, True) for name in expected])

    @unittest.skipUnless(os.environ.get("CYPHER_OWNER_BROWSER"), "optional isolated native WebAuthn browser fixture")
    def test_embedded_owner_lifecycle(self):
        # Start from an already-enrolled relationship, unchanged identity and private state.
        offer=self.op("offer")
        rid=offer["invitation"]["id"]
        self.owner("claim",{"offer":offer})
        self.op("approve",self.identity)
        self.owner("register",{"relationship_id":rid})
        self.call("note",{"relationship_id":rid,"text":"Synthetic retained note"})
        original_contacts=self.call("contacts")
        self.assertEqual(self.op("send",{"body":"Before owner-auth migration"})["status"],"received")
        first_message=self.call("send",{"relationship_id":rid,"body":"Before owner-auth migration"})
        self.owner("deliver",{"message_id":first_message["id"]})
        queued=self.call("send",{"relationship_id":rid,"body":"Pending across owner recovery"})
        previous_identity=self.identity
        old_local_token=self.token
        def rss():
            return int(next(line.split()[1] for line in Path(f"/proc/{self.gateway_process.pid}/status").read_text().splitlines()
                            if line.startswith("VmRSS:")))
        baseline_rss=rss()
        samples=[]
        sample_stop=threading.Event()
        def sample():
            while not sample_stop.wait(0.03):
                try: samples.append(rss())
                except (OSError, StopIteration): pass
        stop(self.gateway_process)
        self.gateway_args[0]=self.gateway

        resource=self.address
        destination=urlsplit(resource)
        issuer=f"{destination.scheme}://{destination.netloc}"
        config_path=Path(self.gateway_args[-1])
        config=json.loads(config_path.read_text())
        auth_dir=self.dir/"authorization"
        auth_dir.mkdir(mode=0o700)
        config["AuthDatabase"]=str(auth_dir/"owner-auth.sqlite")
        config["Owner"]={"Mode":"embedded-oauth","Resource":resource,"Issuer":issuer,"Subject":"kit-owner"}
        config_path.write_bytes(encode(config))
        private_write(self.edge_dir/"owner-oauth-key",os.urandom(32))
        admin=lambda action,*extra: subprocess.run([*self.gateway_args,"-auth-admin",action,*extra],
                                                     env={**os.environ,**self.gateway_env},check=True,capture_output=True)
        bootstrap=admin("bootstrap").stdout.decode().strip()
        # Full-client fixture authorizes the complete advertised scope set.
        # A separate read-only client must still retain its exact limited grant.
        advertised=json.loads((self.installed/"protocol/v1/install.json").read_text())["mcp"]["owner_scopes"]
        clients={"synthetic-full":advertised,"synthetic-read":["identity.read"]}
        class Callback(BaseHTTPRequestHandler):
            def do_GET(self):
                self.send_response(200)
                self.send_header("Content-Type","text/plain")
                self.end_headers()
                self.wfile.write(b"Authorization callback received.")
            def log_message(self,*_):
                pass
        callback=HTTPServer(("127.0.0.1",0),Callback)
        callback_thread=threading.Thread(target=callback.serve_forever,kwargs={"poll_interval":0.02})
        callback_thread.start()
        self.addCleanup(callback.server_close)
        self.addCleanup(callback_thread.join,3)
        self.addCleanup(callback.shutdown)
        redirect=f"http://127.0.0.1:{callback.server_port}/callback"
        for client,scopes in clients.items():
            approved=auth_dir/"client.json"
            private_write(approved,encode({"id":client,"redirect_uris":[redirect],"scopes":scopes}))
            admin("register-client","-auth-client-file",approved)
            approved.unlink()
        def start_embedded():
            if self.native:self.prepare_native()
            self.gateway_process=self.start(self.gateway_args,env=self.gateway_env)
            if self.native:self.backend=self.gateway_process
            self.await_ready(self.gateway_process,lambda: self.http(resource,"owner/identity",{},headers={"Authorization":"Bearer "+old_local_token})[0]==401)
        startup=time.monotonic()
        start_embedded()
        startup_ms=int((time.monotonic()-startup)*1000)
        idle_rss=rss()
        sampler=threading.Thread(target=sample,daemon=True)
        sampler.start()
        self.addCleanup(sampler.join,2)
        self.addCleanup(sample_stop.set)

        def auth_http(method,path,form=None):
            conn=http.client.HTTPSConnection(destination.hostname,destination.port,
                    context=ssl.create_default_context(cafile=str(self.service)),timeout=10)
            try:
                conn.request(method,path,urlencode(form) if form else None,
                             {"Content-Type":"application/x-www-form-urlencoded"} if form else {})
                res=conn.getresponse()
                return res.status,json.loads(res.read())
            finally:
                conn.close()
        old_book=http.client.HTTPSConnection(destination.hostname,destination.port,context=ssl.create_default_context(cafile=str(self.service)),timeout=10)
        try:
            old_book.request("GET","/oauth/book")
            response=old_book.getresponse(); response.read()
            self.assertEqual(response.status,404)
        finally:
            old_book.close()
        metadata=auth_http("GET","/.well-known/oauth-authorization-server")
        self.assertEqual(metadata[0],200)
        self.assertEqual(metadata[1]["issuer"],issuer)
        self.assertEqual(metadata[1]["code_challenge_methods_supported"],["S256"])
        protected=auth_http("GET","/.well-known/oauth-protected-resource/cypher")
        self.assertEqual(protected[1]["authorization_servers"],[issuer])
        browser=self.start([os.environ["CYPHER_OWNER_BROWSER"],ROOT/"conformance/sdk-client/owner-browser.mjs"],
                           stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True)
        def browser_op(op,**kw):
            browser.stdin.write(json.dumps({"op":op,**kw})+"\n")
            browser.stdin.flush()
            self.assertTrue(select.select([browser.stdout],[],[],50)[0],"native ceremony timed out")
            result=json.loads(browser.stdout.readline())
            self.assertTrue(result.get("ok"),f"native ceremony failed: {result.get('stage')} {result.get('phase')} {result.get('location')} {result.get('error')} {result.get('oauthError')} {result.get('consentStatus')} {result.get('consentMessage')} {result.get('status')}")
            return result
        def enroll(client, initial=False):
            verifier=secrets.token_urlsafe(32)
            challenge=base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).decode().rstrip("=")
            state=secrets.token_urlsafe(24)
            scope=" ".join(clients[client])
            query=urlencode({"client_id":client,"redirect_uri":redirect,"response_type":"code","code_challenge":challenge,
                             "code_challenge_method":"S256","scope":scope,"state":state,"resource":resource})
            approval=browser_op("start" if initial else "approve",url=metadata[1]["authorization_endpoint"]+"?"+query,client=client,scopes=scope,resource=resource,**({"issuer":issuer,"bootstrap":bootstrap,"callback":redirect} if initial else {}))
            self.assertEqual(approval.get("state"),state)
            self.assertEqual(approval.get("iss"),issuer)
            self.assertTrue(approval.get("code"),f"consent: {approval.get('error')}")
            status,tokens=auth_http("POST","/oauth/token",{"client_id":client,"grant_type":"authorization_code","redirect_uri":redirect,
                        "code":approval["code"],"code_verifier":verifier,"resource":resource})
            self.assertEqual(status,200,tokens.get("error"))
            self.assertEqual(tokens["token_type"].lower(),"bearer")
            self.assertTrue(tokens["access_token"] and tokens["refresh_token"])
            return tokens
        def status_for(token,op="identity"):
            return self.http(resource,"owner/"+op,{},headers={"Authorization":"Bearer "+token})[0]
        def renew(client,grant):
            status,replacement=auth_http("POST","/oauth/token",{"client_id":client,"grant_type":"refresh_token",
                    "refresh_token":grant["refresh_token"],"resource":resource})
            self.assertEqual(status,200,replacement.get("error"))
            self.assertTrue(replacement["refresh_token"]!=grant["refresh_token"],"refresh credential did not rotate")
            return replacement
        if os.environ.get("CYPHER_OWNER_SDK_MODULE"):
            browser_op("start",issuer=issuer,bootstrap=bootstrap,callback=redirect)
            sdk=browser_op("sdk",client="synthetic-full",scopes=" ".join(clients["synthetic-full"]),resource=resource,
                           trust=str(self.service),owner=self.identity["id"])
            self.assertGreater(sdk["toolCount"],1)
            full=sdk["tokens"]
            print("Official MCP TypeScript SDK connected and listed scoped tools.",flush=True)
        else:
            full=enroll("synthetic-full",initial=True)
            print("One protected authorization session completed: initial virtual passkey, verified sign-in, explicit scope approval, PKCE exchange.",flush=True)
        read=enroll("synthetic-read")
        self.token=full["access_token"]
        self.assertEqual(self.call("identity"),previous_identity)
        self.assertEqual(self.call("contacts"),original_contacts)
        self.assertEqual(self.call("read_note",{"relationship_id":rid})["text"],"Synthetic retained note")
        self.assertEqual(status_for(read["access_token"],"contacts"),403)
        self.assertEqual(status_for(read["refresh_token"]),401)
        self.token=read["access_token"]
        result=self.rpc("tools/list",{})[1]["result"]["tools"]
        self.assertEqual([t["name"] for t in result],["cypher_identity"])
        browser_op("second")
        self.assertEqual(status_for(full["access_token"]),200)
        self.assertEqual(status_for(read["access_token"]),200)
        stop(self.gateway_process)
        start_embedded()
        self.assertEqual(status_for(full["access_token"]),200)
        replacement=renew("synthetic-full",full)
        self.assertEqual(status_for(full["access_token"]),401)
        self.assertEqual(status_for(replacement["access_token"]),200)
        browser_op("revoke",client="synthetic-read")
        self.assertEqual(status_for(read["access_token"]),401)
        self.assertEqual(status_for(replacement["access_token"]),200)
        self.token=replacement["access_token"]
        self.assertEqual(self.op("send",{"body":"During active owner grant"})["status"],"received")
        active_state_bytes=sum(f.stat().st_size for f in auth_dir.iterdir())
        stop(self.gateway_process)
        # The issuer key can be unavailable while the TLS/peer credential and
        # correspondence state remain healthy. Simulate that ordinary outage.
        (self.edge_dir/"owner-oauth-key").rename(self.edge_dir/"disposable-old-oauth-key")
        self.gateway_process=self.start(self.gateway_args,env=self.gateway_env)
        self.await_ready(self.gateway_process,lambda: status_for(replacement["access_token"])==503)
        self.assertEqual(self.op("send",{"body":"While owner authority unavailable"})["status"],"received")
        stop(self.gateway_process)
        # Restore the existing encrypted correspondence checkpoint independently.
        # Auth state is not included and is reset under local administrator custody.
        stop(self.backend)
        self.store.db.close()
        private_write(self.keys_dir/"recovery-vault-key",Fernet.generate_key())
        private_write(self.keys_dir/"recovery-passphrase",os.urandom(32))
        checkpoint_cli=self.checkpoint_cli
        checkpoint=self.dir/"owner-auth-recovery.zip"
        saved=subprocess.run(checkpoint_cli+["backup","--database",self.database,"--owner="+self.identity["id"],
                         "--output",checkpoint],env=self.key_env,check=True,capture_output=True)
        restored=subprocess.run(checkpoint_cli+["restore","--owner="+self.identity["id"],"--checkpoint",checkpoint,
                           "--trusted-sha256",saved.stdout.decode().strip(),"--into",self.dir],env=self.key_env,check=True,capture_output=True)
        restored_dir=Path(restored.stdout.decode().strip())
        self.assertFalse((restored_dir/"owner-auth.sqlite").exists())
        self.database=restored_dir/"owner.sqlite"
        storage_key=(self.keys_dir/storage.KEY_NAME).read_bytes()
        self.keys_dir=restored_dir/"credentials"
        private_write(self.keys_dir/storage.KEY_NAME,storage_key)
        self.store=open_installation(self.database,self.identity["id"],self.keys_dir)
        self.addCleanup(self.store.db.close)
        self.assertEqual(self.store.queued(),[queued])
        if self.native:self.prepare_native()
        else:self.start_backend()
        recovered=admin("recover").stdout.decode().strip()
        private_write(self.edge_dir/"owner-oauth-key",os.urandom(32))
        start_embedded()
        self.assertEqual(status_for(replacement["access_token"]),401)
        # Existing peer delivery still works before there is any recovered owner credential.
        self.assertEqual(self.op("send",{"body":"During owner recovery"})["status"],"received")
        browser_op("recover",bootstrap=recovered)
        fresh=enroll("synthetic-full")
        self.token=fresh["access_token"]
        self.assertEqual(self.call("identity"),previous_identity)
        self.assertEqual(self.call("contacts"),original_contacts)
        self.assertEqual(self.call("read_note",{"relationship_id":rid})["text"],"Synthetic retained note")
        self.owner("deliver",{"message_id":queued["id"]})
        self.assertEqual(self.store.queued(),[])
        self.assertEqual(self.op("send",{"body":"After owner recovery"})["status"],"received")
        after=self.call("send",{"relationship_id":rid,"body":"After owner recovery"})
        self.owner("deliver",{"message_id":after["id"]})
        self.assertEqual(len(self.call("inbox")["items"]),5)
        for _ in range(10):
            self.assertEqual(self.call("identity"),previous_identity)
        print("Integrated footprint:",json.dumps({"baseline_gateway_rss_kib":baseline_rss,
              "embedded_idle_rss_kib":idle_rss,"embedded_after_lifecycle_rss_kib":rss(),
              "embedded_sampled_peak_rss_kib":max([idle_rss,*samples]),
              "startup_to_owner_check_ms":startup_ms,"auth_state_before_recovery_bytes":active_state_bytes,
              "auth_state_bytes":sum(f.stat().st_size for f in auth_dir.iterdir())}),flush=True)
        browser.stdin.close()
        browser.wait(timeout=10)

    def test_service_certificate_and_owner_grant_renewal(self):
        stop(self.gateway_process)
        previous_trust=ssl.create_default_context(cafile=str(self.service))
        self.service,key=credential(self.dir,"renewed",Ed25519PrivateKey.generate(),Usage.SERVER_AUTH)
        private_write(self.edge_dir/"tls.crt",self.service.read_bytes())
        private_write(self.edge_dir/"tls.key",key.read_bytes())
        previous_token=self.token
        self.token=secrets.token_urlsafe(32)
        self.write_local_grant(self.good["scope"].split())
        self.start_gateway()
        self.assertEqual(self.call("identity"),self.identity)
        self.assertEqual(self.http(self.address,"owner/identity",{},headers={"Authorization":"Bearer "+previous_token})[0],401)
        address=urlsplit(self.address)
        old=http.client.HTTPSConnection(address.hostname,address.port,context=previous_trust,timeout=4)
        try:
            with self.assertRaises(ssl.SSLCertVerificationError):
                old.connect()
        finally:
            old.close()

    def test_packaged_initializer_preserves_existing_owner(self):
        retry = subprocess.run(self.init_command, env=self.key_env, cwd=self.dir, capture_output=True)
        self.assertNotEqual(retry.returncode, 0)
        self.assertIn(b"destination must not exist" if self.native else b"Database already exists",retry.stderr)
        self.assertEqual(self.owner("identity"), self.identity)
        self.assertEqual(self.database.stat().st_mode & 0o777, 0o600)

    def test_owner_scope_revocation_and_private_credentials(self):
        status=lambda: self.http(self.address,"owner/identity",{},owner=True)[0]
        self.assertEqual(status(),200)
        self.change_local_scopes(["notes.write"])
        self.assertEqual(status(),403)
        old=self.rotate_local_grant(self.good["scope"].split())
        self.assertEqual(self.http(self.address,"owner/identity",{},headers={"Authorization":"Bearer "+old})[0],401)
        self.assertEqual(status(),200)
        self.assertEqual(self.http(self.address,"owner/identity",{},client=self.clients[1])[0],401)
        self.assertEqual(self.http(self.address,"messages",{},owner=True)[0],403)
        self.assertEqual(self.http(self.address,"messages",{},headers={"Cypher-Peer-DER":"ignored"})[0],403)
        self.assertEqual(self.http(self.address,"owner/no-such-capability",{},owner=True)[0],404)
        key=self.keys_dir/"identity-1.key"
        key.chmod(0o644)
        self.assertNotEqual(self.http(self.address,"owner/offer",{},owner=True)[0],200)
        key.chmod(0o600)
        self.assertEqual(self.owner("offer")["type"],"enrollment_offer")

    def test_host_encrypted_credential(self):
        # Run only in the isolated test machine to keep even machine identity and host keys synthetic.
        if os.environ.get("CYPHER_DISPOSABLE_MACHINE") != "1":
            self.skipTest("requires the isolated readiness machine")
        source=secrets.token_bytes(32)
        name="owner-storage-key"
        vault=self.dir/"test-host-key"
        sealed=self.dir/"encrypted.cred"
        env={**os.environ,"SYSTEMD_CREDENTIAL_SECRET":str(vault)}
        subprocess.run(["systemd-creds","encrypt","--with-key=host","--name="+name,"-",sealed],
                       input=source,env=env,check=True,capture_output=True)
        self.assertTrue(vault.is_file())
        self.assertNotIn(source,sealed.read_bytes())
        recovered=subprocess.run(["systemd-creds","decrypt","--name="+name,sealed,"-"],
                                 env=env,check=True,capture_output=True)
        self.assertEqual(recovered.stdout,source)
        for wrong in (dict(env,SYSTEMD_CREDENTIAL_SECRET=str(self.dir/"other-key")),env):
            credential_name = name if wrong != env else "wrong-name"
            refused=subprocess.run(["systemd-creds","decrypt","--name="+credential_name,sealed,"-"],
                                   env=wrong,capture_output=True)
            self.assertNotEqual(refused.returncode,0)
            self.assertEqual(refused.stdout,b"")

    def test_go_issuer(self):
        offer=self.op("offer")
        rid=offer["invitation"]["id"]
        for _ in range(2):
            self.assertEqual(self.owner("claim",{"offer":offer})["state"],"claimed")
        self.op("approve",dict(self.identity,name="different"),success=False)
        ack=self.op("approve",self.identity)
        self.assertEqual(ack["phase"],"registered")
        self.assertEqual(self.owner("register",{"relationship_id":rid})["state"],"active")
        self.exercise_active(rid)

    def test_python_issuer(self):
        expired=issue_offer(self.store,self.key,(self.keys_dir/"identity-1.der").read_bytes(),int(time.time())-3600)
        self.op("claim",expired,success=False)
        offer=self.owner("offer")
        rid=offer["invitation"]["id"]
        for _ in range(2):
            self.assertEqual(self.op("claim",offer)["state"],"claimed")
        self.assertEqual(self.owner("claimant",{"relationship_id":rid}),self.go_id)
        reg=self.owner("approve",{"relationship_id":rid,"claimant":self.go_id})
        self.assertEqual(self.owner("register",{"relationship_id":rid})["phase"],"registered")
        self.assertEqual(self.op("return-registration")["state"],"active")
        self.exercise_active(rid)

    def exercise_active(self,rid):
        python_note="Look up the poem before Thursday"
        go_note="Ask the station about the reading"
        self.assertEqual(self.call("contacts")["items"][0]["id"],rid)
        self.call("note",{"relationship_id":rid,"text":python_note})
        self.assertEqual(self.call("read_note",{"relationship_id":rid})["text"],python_note)
        self.op("note",{"text":go_note})
        msg=self.call("send",{"relationship_id":rid,"body":"First delivery"})
        validate(msg,"message")
        ack=self.to_go("messages",msg,self.clients[1])
        self.assertEqual(self.to_go("messages",msg,self.clients[1]),ack)
        for invalid in (dict(msg,version=2),dict(msg,extra=True),dict(msg,body="changed at the same ID")):
            self.assertNotEqual(self.http(self.go_address,"messages",invalid,client=self.clients[1])[0],200)
        self.owner("deliver",{"message_id":ack["message_id"]})
        self.assertEqual(self.op("send",{"body":"On my way"})["status"],"received")
        change=self.op("profile",{"name":"Reading room","description":"Thursday"})
        validate(change,"profile_change")
        changed=dict(change,id=secrets.token_urlsafe(24),base_revision=2,actor_id=self.identity["id"],name="Radio hour")
        edit={k:changed[k] for k in ("relationship_id","id","base_revision","name","description")}
        self.assertEqual(self.owner("profile",edit),changed)
        self.assertEqual(self.owner("profile",edit),changed)
        self.assertEqual(self.op("rotate")["key_version"],2)
        self.go_id=self.op("identity")
        old=self.clients[1]
        replacement=Ed25519PrivateKey.generate()
        self.make_identity_files(2,replacement)
        cli=self.checkpoint_cli
        if self.native:stop(self.gateway_process)
        changed=subprocess.run(cli+["rotate","--database",self.database,"--owner="+self.identity["id"]],
                               env=self.key_env,check=True,capture_output=True)
        self.assertEqual(json.loads(changed.stdout)["key_version"],2)
        if self.native:self.start_gateway()
        self.identity=self.owner("identity")
        self.store.db.close()
        self.store=open_installation(self.database,self.identity["id"],self.keys_dir)
        self.addCleanup(self.store.db.close)
        notice=json.loads(self.store.db.execute("SELECT envelope FROM rotation_notices").fetchone()[0])
        self.assertEqual(self.owner("deliver-rotation",{"relationship_id":rid,"key_version":2})["key_version"],2)
        self.to_go("rotations",notice)
        self.assertEqual(self.http(self.go_address,"messages",msg,client=old)[0],403)
        queued=self.owner("send",{"relationship_id":rid,"body":"Queued for after the restart"})
        stop(self.go)
        self.start_second(urlsplit(self.go_address).netloc)
        stop(self.backend)
        self.identity=self.store.identity
        self.store.db.close()
        credential_dir=self.keys_dir
        private_write(credential_dir/"recovery-vault-key",Fernet.generate_key())
        private_write(credential_dir/"recovery-passphrase",os.urandom(32))
        cli=self.checkpoint_cli
        archive=self.dir/"backup.zip"
        save=subprocess.run(cli+["backup","--database",self.database,"--owner="+self.identity["id"],
                                  "--output",archive],env=self.key_env,capture_output=True,check=True)
        trusted=save.stdout.decode().strip()
        restore=cli+["restore","--owner="+self.identity["id"],"--checkpoint",archive,"--into",self.dir]
        refused=subprocess.run(restore+["--trusted-sha256","0"*64],env=self.key_env,capture_output=True)
        self.assertNotEqual(refused.returncode,0)
        self.assertEqual(list(self.dir.glob("cypher-restored-*")),[])
        loaded=subprocess.run(restore+["--trusted-sha256",trusted],env=self.key_env,check=True,capture_output=True)
        restored=Path(loaded.stdout.decode().strip())
        self.database=restored/"owner.sqlite"
        storage_key=(self.keys_dir/storage.KEY_NAME).read_bytes()
        self.keys_dir=restored/"credentials"
        private_write(self.keys_dir/storage.KEY_NAME,storage_key)
        self.store=open_installation(self.database,self.identity["id"],self.keys_dir)
        self.addCleanup(self.store.db.close)
        self.start_backend()
        self.assertEqual(self.store.queued(),[queued])
        ack=self.to_go("messages",queued,self.clients[2])
        self.owner("deliver",{"message_id":ack["message_id"]})
        self.assertEqual(self.store.queued(),[])
        self.assertEqual(self.op("send",{"body":"After recovery"})["status"],"received")
        page=self.call("inbox",{"limit":1})
        self.assertEqual(page["items"][0]["message"]["body"],"On my way")
        following=self.call("inbox",{"after":page["next"],"limit":1})
        self.assertEqual(following["items"][0]["message"]["body"],"After recovery")
        self.assertIsNone(following["next"])
        entry_id=page["items"][0]["message"]["id"]
        self.assertEqual(self.call("read",{"message_id":entry_id}),self.call("read",{"message_id":entry_id}))
        self.assertEqual(self.store.db.execute("SELECT private_note FROM contact_notes").fetchone()[0],python_note)
        peer_store=json.loads((self.go_dir/"state.json").read_bytes())
        self.assertEqual(peer_store["Note"],go_note)
        self.assertNotIn(python_note,json.dumps(peer_store))
        self.assertEqual(peer_store["Profile"]["name"],"Radio hour")
        self.assertEqual(self.store.db.execute("SELECT profile_revision FROM contacts").fetchone()[0],3)
        self.owner("block",{"relationship_id":rid})
        self.op("send",{"body":"Blocked"},success=False)
