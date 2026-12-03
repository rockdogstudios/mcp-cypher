"""Only synthetic legacy fixtures and ordinary encrypted persistence."""
import hashlib
import os
import json
import subprocess
import tarfile
from zipfile import ZipFile
import tempfile
import time
import unittest
from pathlib import Path

from cryptography import x509
from cryptography.fernet import Fernet
from cryptography.hazmat.primitives import serialization
from cryptography.x509.oid import ExtendedKeyUsageOID
from key_lifecycle import backup_key
from storage import open_installation
from recovery import seal_checkpoint
from reference import Installation, new_identity, ROOT
from test_peer_https import credential
import storage


class Storage(unittest.TestCase):
    def test_legacy_migration_and_optional_checkpoint(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder=Path(tmp);keys=folder/"keys";keys.mkdir(mode=0o700)
            key,identity=new_identity("SYNTHETIC-OWNER-6C3A","Synthetic private name","https://a.example/cypher")
            _,peer=new_identity("SYNTHETIC-PEER-6C3A","Synthetic peer description","https://b.example/cypher")
            cert,pem=credential(folder,"identity",key,ExtendedKeyUsageOID.CLIENT_AUTH)
            def private(path,value):
                path.touch(mode=0o600);path.write_bytes(value)
            private(keys/"identity-1.key",pem.read_bytes())
            private(keys/"identity-1.der",x509.load_pem_x509_certificate(cert.read_bytes()).public_bytes(serialization.Encoding.DER))
            secret=os.urandom(32);private(keys/storage.KEY_NAME,secret)
            source=folder/"legacy.sqlite";source.touch(mode=0o600)
            # Explicit legacy fixture, not the default initialized runtime.
            model=Installation(source,identity)
            invitation=model.issue(int(time.time()))
            model.claim(invitation["id"],invitation["token"],peer,int(time.time()))
            rid=invitation["id"]
            marker="SYNTHETIC-LEGACY-NOTE-6C3A"
            with model.db:
                model.db.execute("PRAGMA user_version=19")
                model.db.execute("INSERT INTO contact_notes VALUES(?,?,?)",(rid,marker,int(time.time())))
            vault=Fernet.generate_key();password=os.urandom(32)
            sealed=seal_checkpoint(model,vault);wrapped=backup_key(model,key,password)
            model.db.close()
            before=source.read_bytes()
            self.assertIn(marker.encode(),before)
            dest=folder/"encrypted.sqlite"
            candidate = folder/"candidate"
            with tarfile.open(os.environ["CYPHER_REVIEW_CANDIDATE"]) as archive:
                archive.extractall(candidate, filter="data")
            historical = ROOT/"release/cypher-0.1.0-beta.2/cypher-0.1.0-beta.2-offline-admin.tar.gz"
            self.assertEqual(hashlib.sha256(historical.read_bytes()).hexdigest(),
                             "5934b742ca138a19efc7c70c2fdce548be7c8b3d00197597388b4e19d451e6ef")
            with tarfile.open(historical) as archive:
                archive.extractall(folder/"beta2", filter="data")
            native = [candidate/"bin/cypher-gateway", "-storage-admin"]
            python = ["python3", folder/"beta2/runtime/checkpoint.py"]
            owner = "--owner="+identity["id"]
            env = dict(os.environ, CREDENTIALS_DIRECTORY=str(keys))
            def run(cmd, check=True):
                result = subprocess.run(cmd, env=env, capture_output=True, text=True)
                if check:
                    self.assertEqual(result.returncode,0,result.stderr)
                return result
            migrate = native+["migrate", "--source", source, "--database", dest, owner]
            self.assertEqual(run(migrate).stdout.strip(),identity["id"])
            self.assertEqual(before,source.read_bytes())
            self.assertNotIn(marker.encode(),dest.read_bytes())
            installed=open_installation(dest,identity["id"],str(keys))
            self.assertEqual(installed.identity,identity)
            self.assertEqual(installed.db.execute("SELECT private_note FROM contact_notes").fetchone()[0],marker)
            # Transaction rollback journal stores encrypted pages too.
            db=installed.db
            db.execute("PRAGMA journal_mode=DELETE");db.execute("BEGIN IMMEDIATE")
            db.execute("UPDATE contact_notes SET private_note=?",(marker+"-changed",))
            journal=Path(str(dest)+"-journal")
            self.assertTrue(journal.exists());self.assertNotIn(marker.encode(),journal.read_bytes())
            db.rollback()
            self.assertEqual(db.execute("SELECT private_note FROM contact_notes").fetchone()[0],marker)
            installed.db.close()
            private(keys/"recovery-vault-key",vault)
            private(keys/"recovery-passphrase",password)
            legacy = folder/"plaintext-checkpoint.zip"
            with ZipFile(legacy,"w") as archive:
                archive.writestr("identity.json",json.dumps(identity))
                archive.writestr("client.der",(keys/"identity-1.der").read_bytes())
                archive.writestr("signing.pk8",wrapped)
                archive.writestr("database.fernet",sealed)
            for writer, reader, name in [(python,native,"beta2"),(native,python,"native"),(None,native,"legacy")]:
                with self.subTest(writer=name):
                    # Restore under a different at-rest key on the replacement host.
                    (keys/storage.KEY_NAME).write_bytes(secret)
                    checkpoint=legacy
                    if writer:
                        checkpoint=folder/(name+".zip")
                        saved=run(writer+["backup","--database",dest,"--output",checkpoint,owner])
                        self.assertEqual(saved.stdout.strip(),hashlib.sha256(checkpoint.read_bytes()).hexdigest())
                    pin=hashlib.sha256(checkpoint.read_bytes()).hexdigest()
                    new_key=os.urandom(32)
                    (keys/storage.KEY_NAME).write_bytes(new_key)
                    restore=reader+["restore","--checkpoint",checkpoint,"--into",folder,owner]
                    before_dirs=set(folder.glob("cypher-restored-*"))
                    self.assertNotEqual(run(restore+["--trusted-sha256","0"*64],False).returncode,0)
                    self.assertEqual(before_dirs,set(folder.glob("cypher-restored-*")))
                    restored=Path(run(restore+["--trusted-sha256",pin]).stdout.strip())
                    for suffix in ["key","der"]:
                        f="identity-1."+suffix
                        self.assertEqual((keys/f).read_bytes(),(restored/"credentials"/f).read_bytes())
                    self.assertNotIn(marker.encode(),(restored/"owner.sqlite").read_bytes())
                    reopened=open_installation(restored/"owner.sqlite",identity["id"],str(keys))
                    try:
                        self.assertEqual(reopened.identity,identity)
                        self.assertEqual(reopened.db.execute("PRAGMA user_version").fetchone()[0],19)
                        self.assertEqual(reopened.db.execute("SELECT private_note FROM contact_notes").fetchone()[0],marker)
                    finally:
                        reopened.db.close()
            self.assertNotEqual(run(migrate,False).returncode,0)
            self.assertEqual(source.read_bytes(),before)
