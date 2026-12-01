"""Cold backup and recovery under the owner's credential directory."""
import argparse
import hashlib
import hmac
import json
import os
import shutil
import tempfile
import time
from pathlib import Path
from zipfile import ZIP_STORED, ZipFile

from cryptography.hazmat.primitives import serialization
from cryptography import x509

from key_lifecycle import backup_key, key_id, rotate_owner
from local_backend import credential, identity_credentials, open_installation, require_private_directory
from recovery import restore_checkpoint, seal_checkpoint


def file_digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def backup(database, owner, directory, destination):
    require_private_directory(destination.parent)
    store = open_installation(database, owner)
    try:
        pem, der = identity_credentials(store, directory)
        key = serialization.load_pem_private_key(pem, password=None)
        if key_id(x509.load_der_x509_certificate(der).public_key()) != store.identity["public_key"]:
            raise ValueError("certificate differs from current identity")
        wrapped = backup_key(store, key, credential(directory, "recovery-passphrase"))
        sealed = seal_checkpoint(store, credential(directory, "recovery-vault-key"))
        with tempfile.TemporaryDirectory(dir=destination.parent) as tmp:
            path = Path(tmp)/"checkpoint.zip"
            with ZipFile(path, "x", compression=ZIP_STORED) as archive:
                archive.writestr("identity.json", json.dumps(store.identity))
                archive.writestr("client.der", der)
                archive.writestr("signing.pk8", wrapped)
                archive.writestr("database.fernet", sealed)
            digest = file_digest(path)
            os.link(path, destination)
        return digest
    finally:
        store.db.close()


def restore(path, expected_digest, owner, directory, parent):
    require_private_directory(parent)
    with path.open("rb") as stream:
        if not hmac.compare_digest(hashlib.file_digest(stream, "sha256").hexdigest(), expected_digest):
            raise ValueError("checkpoint differs from the owner's trusted digest")
        stream.seek(0)
        with ZipFile(stream) as archive:
            if sorted(archive.namelist()) != ["client.der","database.fernet","identity.json","signing.pk8"]:
                raise ValueError("invalid checkpoint inventory")
            sealed, wrapped, der = (archive.read(n) for n in ("database.fernet","signing.pk8","client.der"))
            identity = json.loads(archive.read("identity.json"))
    if identity["id"] != owner or key_id(x509.load_der_x509_certificate(der).public_key()) != identity["public_key"]:
        raise ValueError("checkpoint identity mismatch")
    restored = Path(tempfile.mkdtemp(prefix="cypher-restored-", dir=parent))
    try:
        key = restore_checkpoint(sealed, hashlib.sha256(sealed).hexdigest(),
                                 credential(directory, "recovery-vault-key"), identity, wrapped,
                                 credential(directory, "recovery-passphrase"), restored/"owner.sqlite")
        credentials = restored/"credentials"
        credentials.mkdir(mode=0o700)
        prefix = "identity-"+str(identity["key_version"])
        (credentials/(prefix+".der")).write_bytes(der)
        (credentials/(prefix+".key")).write_bytes(key.private_bytes(
            serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8, serialization.NoEncryption()))
        return restored
    except BaseException:
        shutil.rmtree(restored)
        raise


def rotate(database, owner, directory):
    store = open_installation(database, owner)
    try:
        pem, _ = identity_credentials(store, directory)
        old = serialization.load_pem_private_key(pem, password=None)
        version = store.identity["key_version"] + 1
        prefix = "identity-" + str(version)
        new = serialization.load_pem_private_key(credential(directory, prefix+".key"), password=None)
        rotate_owner(store, old, new, credential(directory, prefix+".der"), int(time.time()))
        return {"owner":owner, "key_version":version}
    finally:
        store.db.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command",required=True)
    save = commands.add_parser("backup")
    save.add_argument("--database",type=Path,required=True)
    save.add_argument("--output",type=Path,required=True)
    load = commands.add_parser("restore")
    load.add_argument("--checkpoint",type=Path,required=True)
    load.add_argument("--trusted-sha256",required=True)
    load.add_argument("--into",type=Path,required=True)
    change = commands.add_parser("rotate")
    change.add_argument("--database",type=Path,required=True)
    for command in (save,load,change):
        command.add_argument("--owner",required=True)
    args=parser.parse_args()
    os.umask(0o077)
    directory=os.environ["CREDENTIALS_DIRECTORY"]
    if args.command=="rotate":
        print(json.dumps(rotate(args.database,args.owner,directory)))
    elif args.command=="backup":
        print(backup(args.database,args.owner,directory,args.output))
    else:
        print(restore(args.checkpoint,args.trusted_sha256,args.owner,directory,args.into))
