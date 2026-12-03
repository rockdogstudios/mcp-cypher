"""Legacy plaintext SQLite checkpoints used by the independent synthetic peer."""
import hashlib
import hmac
import os
import sqlite3
import tempfile
from pathlib import Path

from cryptography.fernet import Fernet

from key_lifecycle import recover_key
from reference import Installation


def seal_checkpoint(installation, recovery_key):
    snapshot = sqlite3.connect(":memory:")
    try:
        installation.db.backup(snapshot)
        return Fernet(recovery_key).encrypt(snapshot.serialize())
    finally:
        snapshot.close()


def restore_checkpoint(ciphertext, trusted_digest, recovery_key, identity, wrapped_key, password, destination):
    if not hmac.compare_digest(hashlib.sha256(ciphertext).hexdigest(), trusted_digest):
        raise ValueError("unexpected checkpoint digest")
    destination = Path(destination)
    if destination.exists():
        raise FileExistsError(destination)
    with tempfile.TemporaryDirectory(dir=destination.parent) as temp:
        staging = Path(temp)/"fixture.sqlite"
        db = sqlite3.connect(staging)
        source = sqlite3.connect(":memory:")
        try:
            source.deserialize(Fernet(recovery_key).decrypt(ciphertext))
            source.backup(db)
        finally:
            source.close()
            db.close()
        restored = Installation(staging, identity)
        try:
            key = recover_key(restored, wrapped_key, password)
        finally:
            restored.db.close()
        os.link(staging, destination)
        return key
