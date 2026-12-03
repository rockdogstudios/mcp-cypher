"""Initialize a new owner installation from credentials already provisioned by the host."""
import argparse
import json
import os
import tempfile
import time
from pathlib import Path

from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

from key_lifecycle import certificate_key
from storage_admin import credential, require_private_directory
from reference import Installation, public_identity
import storage


def initialize(destination, directory, name, description, endpoint):
    require_private_directory(destination.parent)
    if not name.strip() or not description.strip():
        raise ValueError("owner name and description are required")
    pem = credential(directory, "identity-1.key")
    key = serialization.load_pem_private_key(pem, password=None)
    if not isinstance(key, Ed25519PrivateKey):
        raise ValueError("Ed25519 identity key required")
    identity = public_identity(name, description, endpoint, key.public_key())
    certificate_key(credential(directory, "identity-1.der"), identity, int(time.time()))
    storage_key = credential(directory, storage.KEY_NAME)
    storage.key_sql(storage_key)
    with tempfile.TemporaryDirectory(dir=destination.parent) as temp:
        staging = Path(temp) / "owner.sqlite"
        staging.touch(mode=0o600)
        db = storage.connect(staging, storage_key, create=True)
        try:
            Installation(staging, identity, connection=db)
            storage.verify(db)
        finally:
            db.close()
        # The winner publishes a complete database. Concurrent initializers cannot replace it.
        os.link(staging, destination)
    return identity


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--database", required=True, type=Path)
    parser.add_argument("--endpoint", required=True)
    parser.add_argument("--name", required=True)
    parser.add_argument("--description", required=True)
    args = parser.parse_args()
    os.umask(0o077)
    try:
        result = initialize(args.database, os.environ["CREDENTIALS_DIRECTORY"], args.name, args.description, args.endpoint)
    except FileExistsError:
        parser.exit(1, "Database already exists. Open it with its existing owner ID.\n")
    print(json.dumps(result))
