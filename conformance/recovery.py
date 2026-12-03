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
import storage

# The existing Fernet checkpoint format stays the outer authenticated envelope.
# A new payload carries an independent, one-use SQLCipher snapshot key and
# encrypted database. Legacy Fernet-wrapped SQLite images remain readable.
SNAPSHOT = b"cypher-sqlcipher-checkpoint-v1\x00"


def seal_checkpoint(installation, recovery_key):
    """Call after quiescing writers. No plaintext snapshot is written to disk."""
    vault = Fernet(recovery_key)
    if isinstance(installation.db, storage.cipher.Connection):
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp)/"snapshot.sqlite"
            path.touch(mode=0o600)
            key = os.urandom(32)
            snapshot = storage.connect(path, key, create=True)
            try:
                installation.db.backup(snapshot)
                storage.verify(snapshot)
            finally:
                snapshot.close()
            return vault.encrypt(SNAPSHOT + key + path.read_bytes())
    # Only the standalone, uninstalled conformance model uses ordinary SQLite.
    snapshot = sqlite3.connect(":memory:")
    try:
        installation.db.backup(snapshot)
        return vault.encrypt(snapshot.serialize())
    finally:
        snapshot.close()


def restore_checkpoint(ciphertext, trusted_digest, recovery_key, identity, wrapped_key, password,
                       destination, *, storage_key=None):
    """Restore only to a new database after fencing the former writer and verifying currency."""
    if not hmac.compare_digest(hashlib.sha256(ciphertext).hexdigest(), trusted_digest):
        raise ValueError("unexpected or stale checkpoint")
    plaintext = Fernet(recovery_key).decrypt(ciphertext)
    dest = Path(destination)
    if dest.exists():
        raise FileExistsError("restore destination already exists")
    with tempfile.TemporaryDirectory(dir=dest.parent) as temp:
        staging = Path(temp)/"restored.sqlite"
        staging.touch(mode=0o600)
        if plaintext.startswith(SNAPSHOT):
            if storage_key is None:
                raise PermissionError("storage credential required")
            offset = len(SNAPSHOT)
            source_path = Path(temp)/"snapshot.sqlite"
            source_path.touch(mode=0o600)
            source_path.write_bytes(plaintext[offset+32:])
            source = storage.connect(source_path, plaintext[offset:offset+32])
            try:
                storage.verify(source)
                target = storage.connect(staging, storage_key, create=True)
                try:
                    source.backup(target)
                finally:
                    target.close()
            finally:
                source.close()
        elif plaintext.startswith(storage.SQLITE_HEADER):
            # The previous checkpoint holds a legacy plaintext SQLite image
            # inside Fernet. Decrypt and deserialize in memory only.
            source = sqlite3.connect(":memory:")
            try:
                source.execute("PRAGMA temp_store=MEMORY")
                source.deserialize(plaintext)
                if (source.execute("PRAGMA integrity_check").fetchall() != [("ok",)]
                        or source.execute("PRAGMA foreign_key_check").fetchone()):
                    raise ValueError("invalid SQLite checkpoint")
                if source.execute("SELECT id,public_key,key_version FROM identity").fetchall() != [
                        (identity["id"], identity["public_key"], identity["key_version"])]:
                    raise ValueError("checkpoint belongs to another installation or key version")
                if storage_key is None:
                    # Standalone legacy conformance model, never the runtime CLI.
                    target = sqlite3.connect(staging)
                    try:
                        source.backup(target)
                    finally:
                        target.close()
                else:
                    target = storage.connect(staging, storage_key, create=True)
                    try:
                        target.executescript("\n".join(source.iterdump()))
                    finally:
                        target.close()
            finally:
                source.close()
        else:
            raise ValueError("unknown checkpoint format")
        db = storage.connect(staging, storage_key) if storage_key is not None else None
        try:
            restored = Installation(staging, identity, connection=db)
            if storage_key is not None:
                storage.verify(restored.db)
            private_key = recover_key(restored, wrapped_key, password)
        finally:
            if db is not None:
                db.close()
            elif "restored" in locals():
                restored.db.close()
        # Both files are on the same filesystem. Never replace a running installation.
        os.link(staging, dest)
        return private_key
