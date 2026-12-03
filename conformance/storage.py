"""Encrypted owner-local SQLite. The host supplies a separate 32-byte storage key.

SQLCipher handles pages, indexes and rollback/WAL encryption. No field-level
encryption, custom transaction engine, plaintext temporary database or key file.
"""
import os
import resource
import stat
from pathlib import Path

import sqlcipher3 as cipher

KEY_NAME = "owner-storage-key"
SQLITE_HEADER = b"SQLite format 3\x00"


def private_file(path):
    info = Path(path).lstat()
    if (not stat.S_ISREG(info.st_mode) or info.st_uid != os.geteuid()
            or info.st_mode & 0o077 or info.st_nlink != 1):
        raise PermissionError("private owner database required")


def key_sql(key):
    if not isinstance(key, bytes) or len(key) != 32:
        raise PermissionError("32-byte owner storage credential required")
    return '"x\'' + key.hex() + '\'"'


def connect(path, key, *, create=False, readonly=False):
    """Open only an encrypted database; the only creation sites use private staging."""
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    path = Path(path)
    private_file(path)
    if not create:
        with path.open("rb") as stream:
            header = stream.read(16)
        if len(header) != 16 or header == SQLITE_HEADER:
            raise PermissionError("encrypted owner database required; migrate offline")
    elif path.stat().st_size:
        raise ValueError("new encrypted database staging file required")
    value = key_sql(key)
    if create and readonly:
        raise ValueError("cannot create a read-only database")
    db = cipher.connect(path.absolute().as_uri() + ("?mode=ro" if readonly else "?mode=rw"), uri=True,
                        isolation_level="IMMEDIATE")
    try:
        version = db.execute("PRAGMA cipher_version").fetchone()
        if not version or version[0] != "4.20.0 community":
            raise RuntimeError("reviewed SQLCipher engine required")
        # Set before any schema read. Never interpolate application input.
        db.execute("PRAGMA cipher_log_level=NONE")
        db.execute("PRAGMA key=" + value)
        db.execute("PRAGMA cipher_memory_security=ON")
        db.execute("PRAGMA temp_store=MEMORY")
        db.execute("PRAGMA mmap_size=0")
        db.execute("PRAGMA synchronous=FULL")
        options = {row[0] for row in db.execute("PRAGMA compile_options")}
        if not ({"TEMP_STORE=2", "TEMP_STORE=3"} & options) or db.execute(
                "PRAGMA temp_store").fetchone()[0] != 2:
            raise RuntimeError("memory-only SQLite temporary storage required")
        # A wrong key, malformed file or plaintext file cannot open or create a schema.
        db.execute("SELECT count(*) FROM sqlite_master").fetchone()
        db.row_factory = cipher.Row
        return db
    except BaseException:
        db.close()
        raise


def verify(db):
    if (db.execute("PRAGMA cipher_integrity_check").fetchone() is not None
            or [tuple(row) for row in db.execute("PRAGMA integrity_check")] != [("ok",)]
            or db.execute("PRAGMA foreign_key_check").fetchone() is not None):
        raise ValueError("encrypted database integrity check failed")
