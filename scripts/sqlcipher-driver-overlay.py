"""Narrow, build-only integration for pinned go-sqlite3 v1.14.53.

Apply only to the disposable vendored source, never the module cache.
SQLCipher requires its key before startup PRAGMAs touch database pages.
No cryptographic algorithm or database engine is modified.
"""
import pathlib
import sys

file=pathlib.Path(sys.argv[1])/"vendor/github.com/mattn/go-sqlite3/sqlite3.go"
source=file.read_text()
needle="\tConnectHook func(*SQLiteConn) error\n"
before="\t// Busy timeout\n"
if source.count(needle)!=1 or source.count(before)!=1:
    raise RuntimeError("unexpected pinned driver layout")
source=source.replace(needle,needle+"\tBeforePragmas func(*SQLiteConn) error // Cypher SQLCipher first-operation hook\n")
source=source.replace(before,"\tif d.BeforePragmas != nil { if err := d.BeforePragmas(conn); err != nil { return fail(err) } }\n\n"+before)
file.write_text(source)
