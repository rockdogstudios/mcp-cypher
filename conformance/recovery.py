"""Owner-controlled cold recovery; the caller supplies a trusted current checkpoint digest."""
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
    """Call after quiescing writers. Keep the vault key and latest digest outside this snapshot."""
    snapshot = sqlite3.connect(":memory:")
    try:
        installation.db.backup(snapshot)
        return Fernet(recovery_key).encrypt(snapshot.serialize())
    finally:
        snapshot.close()


def restore_checkpoint(ciphertext, trusted_digest, recovery_key, identity, wrapped_key, password, destination):
    """Restore only to a new database after fencing the former writer and verifying currency."""
    if not hmac.compare_digest(hashlib.sha256(ciphertext).hexdigest(), trusted_digest):
        raise ValueError("unexpected or stale checkpoint")
    plaintext = Fernet(recovery_key).decrypt(ciphertext)
    dest = Path(destination)
    source = sqlite3.connect(":memory:")
    try:
        source.deserialize(plaintext)
        if source.execute("PRAGMA integrity_check").fetchall() != [("ok",)] or source.execute("PRAGMA foreign_key_check").fetchone():
            raise ValueError("invalid SQLite checkpoint")
        if source.execute("SELECT id,public_key,key_version FROM identity").fetchall() != [
                (identity["id"], identity["public_key"], identity["key_version"])]:
            raise ValueError("checkpoint belongs to another installation or key version")
        with tempfile.TemporaryDirectory(dir=dest.parent) as temp:
            staging = Path(temp)/"restored.sqlite"
            staging.touch(mode=0o600)
            database = sqlite3.connect(staging)
            try:
                source.backup(database)
            finally:
                database.close()
            restored = Installation(staging,identity)
            try:
                private_key = recover_key(restored, wrapped_key, password)
            finally:
                restored.db.close()
            # Both files are on the same filesystem. Never replace a running installation.
            os.link(staging, dest)
            return private_key
    finally:
        source.close()
