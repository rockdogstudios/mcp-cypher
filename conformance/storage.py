"""Encrypted owner-local SQLite. The host supplies a separate 32-byte storage key.

SQLCipher handles pages, indexes and rollback/WAL encryption. No field-level
encryption, custom transaction engine, plaintext temporary database or key file.
"""
import os
import resource
import stat
from pathlib import Path

import sqlcipher3 as cipher
from reference import Installation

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


def connect(path, key):
    """Open only an encrypted database; the only creation sites use private staging."""
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    path = Path(path)
    private_file(path)
    with path.open("rb") as stream:
        header = stream.read(16)
    if len(header) != 16 or header == SQLITE_HEADER:
        raise PermissionError("encrypted owner database required")
    value = key_sql(key)
    db = cipher.connect(path.absolute().as_uri() + "?mode=rw", uri=True,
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


def credential(directory, name):
    flags = os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC
    parent = os.open(directory, flags | os.O_DIRECTORY)
    try:
        st = os.fstat(parent)
        if st.st_uid not in (0, os.geteuid()) or st.st_mode & 0o077:
            raise PermissionError("private credential directory required")
        with os.fdopen(os.open(name, flags | os.O_NONBLOCK, dir_fd=parent), "rb") as f:
            st = os.fstat(f.fileno())
            if (not stat.S_ISREG(st.st_mode) or st.st_nlink != 1 or st.st_uid not in (0, os.geteuid())
                    or st.st_mode & 0o077 or not 0 < st.st_size <= 65536):
                raise PermissionError("private credential file required")
            return f.read(65537)
    finally:
        os.close(parent)


def open_installation(path, owner_id, directory):
    require_private_directory(path.parent)
    db = connect(path, credential(directory, KEY_NAME))
    try:
        rows = db.execute("SELECT * FROM identity").fetchall()
        if len(rows) != 1 or rows[0]["id"] != owner_id:
            raise ValueError("local owner mismatch")
        identity = dict(rows[0], type="identity", version=1)
        return Installation(path, identity, connection=db)
    except BaseException:
        db.close()
        raise


def require_private_directory(directory):
    info = directory.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077:
        raise PermissionError("use a private service directory")
