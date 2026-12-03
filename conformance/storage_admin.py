"""Cold administration helpers for legacy state, isolated from the native live core."""
import os
import stat
from reference import Installation
import storage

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
    db = storage.connect(path, credential(directory, storage.KEY_NAME))
    try:
        rows = db.execute("SELECT * FROM identity").fetchall()
        if len(rows) != 1 or rows[0]["id"] != owner_id:
            raise ValueError("local owner mismatch")
        identity = dict(rows[0], type="identity", version=1)
        return Installation(path, identity, connection=db)
    except BaseException:
        db.close()
        raise


def identity_credentials(store, directory):
    prefix = "identity-" + str(store.identity["key_version"])
    return credential(directory, prefix + ".key"), credential(directory, prefix + ".der")


def require_private_directory(directory):
    info = directory.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.geteuid() or info.st_mode & 0o077:
        raise PermissionError("use a private service directory")
