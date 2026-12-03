"""Cold, explicit, non-destructive migration of one legacy SQLite database."""
import argparse
import hashlib
import os
import tempfile
import time
from pathlib import Path

from key_lifecycle import certificate_key, key_id
from cryptography.hazmat.primitives import serialization
from local_backend import credential, require_private_directory
from reference import Installation
import storage


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").digest()


def migrate(source, destination, owner, directory):
    for parent in (source.parent, destination.parent):
        require_private_directory(parent)
    storage.private_file(source)
    if destination.exists() or source == destination:
        raise FileExistsError("migration requires a new path")
    if any(Path(str(source) + suffix).exists() for suffix in ("-wal", "-shm", "-journal")):
        raise ValueError("stop all legacy writers and resolve SQLite sidecars before migration")
    with source.open("rb") as stream:
        if stream.read(16) != storage.SQLITE_HEADER:
            raise ValueError("expected a stopped legacy SQLite database")
    original = digest(source)
    key = credential(directory, storage.KEY_NAME)
    with tempfile.TemporaryDirectory(dir=destination.parent) as tmp:
        staging = Path(tmp) / "encrypted.sqlite"
        staging.touch(mode=0o600)
        db = storage.connect(staging, key, create=True)
        try:
            # Open legacy bytes read-only. All newly written pages are encrypted.
            db.execute("ATTACH DATABASE ? AS legacy KEY ''",
                       (source.absolute().as_uri() + "?mode=ro&immutable=1",))
            if ([tuple(row) for row in db.execute("PRAGMA legacy.integrity_check")] != [("ok",)]
                    or db.execute("PRAGMA legacy.foreign_key_check").fetchone()):
                raise ValueError("legacy database integrity check failed")
            db.execute("SELECT sqlcipher_export('main','legacy')").fetchone()
            db.execute("DETACH DATABASE legacy")
            rows = db.execute("SELECT * FROM identity").fetchall()
            if len(rows) != 1 or rows[0]["id"] != owner:
                raise ValueError("legacy owner mismatch")
            identity = dict(rows[0], type="identity", version=1)
            prefix = f"identity-{identity['key_version']}"
            certificate_key(credential(directory, prefix + ".der"), identity, int(time.time()))
            signing = serialization.load_pem_private_key(credential(directory, prefix + ".key"), password=None)
            if key_id(signing.public_key()) != identity["public_key"]:
                raise ValueError("legacy signing key mismatch")
            Installation(staging, identity, connection=db)
            storage.verify(db)
        finally:
            db.close()
        if original != digest(source) or any(Path(str(source) + suffix).exists()
                    for suffix in ("-wal", "-shm", "-journal")):
            raise ValueError("legacy database changed; migration not published")
        # Never replace the original or an existing destination.
        os.link(staging, destination)
    return identity["id"]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", required=True, type=Path)
    parser.add_argument("--database", required=True, type=Path)
    parser.add_argument("--owner", required=True)
    args = parser.parse_args()
    os.umask(0o077)
    print(migrate(args.source, args.database, args.owner, os.environ["CREDENTIALS_DIRECTORY"]))
