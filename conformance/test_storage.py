"""Only synthetic legacy fixtures and ordinary encrypted persistence."""
import hashlib
import os
import sqlite3
import tempfile
import time
import unittest
from pathlib import Path

from cryptography import x509
from cryptography.fernet import Fernet
from cryptography.hazmat.primitives import serialization
from cryptography.x509.oid import ExtendedKeyUsageOID
from key_lifecycle import backup_key
from storage_admin import open_installation
from migrate_storage import migrate
from recovery import restore_checkpoint, seal_checkpoint
from reference import Installation, new_identity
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
                model.db.execute("INSERT INTO contact_notes VALUES(?,?,?)",(rid,marker,int(time.time())))
            vault=Fernet.generate_key();password=os.urandom(32)
            sealed=seal_checkpoint(model,vault);wrapped=backup_key(model,key,password)
            model.db.close()
            before=source.read_bytes()
            self.assertIn(marker.encode(),before)
            dest=folder/"encrypted.sqlite"
            self.assertEqual(migrate(source,dest,identity["id"],str(keys)),identity["id"])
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
            new_sealed=seal_checkpoint(installed,vault);installed.db.close()
            for i,checkpoint in enumerate((sealed,new_sealed)):
                restored=folder/f"restored-{i}.sqlite"
                new_key=os.urandom(32)
                restore_checkpoint(checkpoint,hashlib.sha256(checkpoint).hexdigest(),vault,identity,wrapped,password,restored,storage_key=new_key)
                self.assertNotIn(marker.encode(),restored.read_bytes())
                self.assertFalse(restored.read_bytes().startswith(storage.SQLITE_HEADER))
                unwrapped=storage.connect(restored,new_key)
                try:
                    self.assertEqual(unwrapped.execute("SELECT private_note FROM contact_notes").fetchone()[0],marker)
                finally:unwrapped.close()
            with self.assertRaises(FileExistsError):
                migrate(source,dest,identity["id"],str(keys))
            self.assertEqual(source.read_bytes(),before)
