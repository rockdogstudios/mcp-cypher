# Reproducible Build and Readiness Verification

Cypher's native correspondence core requires SQLCipher 4.20.0 Community and refuses plaintext SQLite fallback. Both the Go native build/test path and the Python conformance suite verify exact pinned SHA-256 digests and fail closed when prerequisites are absent.

## Pinned prerequisites

| Prerequisite | Artifact | Pinned SHA-256 |
|---|---|---|
| Native Go SQLCipher amalgamation (`CYPHER_SQLCIPHER_SOURCE`) | `sqlcipher3-0.6.5.tar.gz` (official PyPI sdist) | `368a77f1bc8f6a5b88a7b0774bcf681dc8127511948727a359223629efd9d634` |
| Python conformance SQLCipher module (`CYPHER_SQLCIPHER_MODULE`) | `sqlcipher3==0.6.5` CPython 3.11/3.12 manylinux x86-64 wheel | Pinned in [`conformance/storage-requirements.txt`](../conformance/storage-requirements.txt) |
| Host build toolchain | Go 1.27 (`transport/go.mod`), `gcc`, `ar`, OpenSSL 3 (`libcrypto.so.3`), `bwrap`, Python 3.11/3.12 (`cryptography`, `jsonschema`) | — |

## 1. Prepare disposable SQLCipher prerequisites

```sh
prereqs=$(mktemp -d)

# 1a. Download and verify the pinned SQLCipher 4.20.0 sdist for native Go builds/tests
python3 -m pip download --no-deps --no-binary :all: --no-build-isolation -d "$prereqs/src" sqlcipher3==0.6.5
printf '%s  %s\n' \
  368a77f1bc8f6a5b88a7b0774bcf681dc8127511948727a359223629efd9d634 \
  "$prereqs/src/sqlcipher3-0.6.5.tar.gz" | sha256sum -c -

CYPHER_SQLCIPHER_SOURCE="$prereqs/src/sqlcipher3-0.6.5.tar.gz" \
  ./scripts/build-sqlcipher-lib "$prereqs/native-sqlcipher"

# 1b. Install the pinned SQLCipher wheel for Python conformance tests
python3 -m pip install --require-hashes --no-deps --only-binary :all: \
  -r conformance/storage-requirements.txt --target "$prereqs/py-sqlcipher"
```

## 2. Build a reproducible Linux amd64 archive

```sh
CYPHER_SQLCIPHER_SOURCE="$prereqs/src/sqlcipher3-0.6.5.tar.gz" \
  ./scripts/build-correspondence "$prereqs/cypher-candidate.tar.gz"
```

`scripts/build-correspondence` verifies the sdist SHA-256, compiles `libsqlite3.a` with `-DSQLITE_HAS_CODEC=1 -DSQLITE_TEMP_STORE=2 -DSQLITE_OMIT_LOAD_EXTENSION`, applies `scripts/sqlcipher-driver.patch` to a temporary vendored copy of `github.com/mattn/go-sqlite3`, builds `cypher-gateway` with `-tags "libsqlite3 sqlite_omit_load_extension sqlite_serialize" -trimpath -buildvcs=false`, and writes a deterministic archive.

## 3. Run full isolated readiness checks

```sh
CYPHER_NATIVE_LIBDIR="$prereqs/native-sqlcipher" \
CYPHER_SQLCIPHER_MODULE="$prereqs/py-sqlcipher" \
  ./scripts/check-readiness "$prereqs/cypher-candidate.tar.gz"
```

`scripts/check-readiness` runs inside `bwrap --unshare-all` with no host home, credentials, or external network:
- Fails fast with exit code `2` if `CYPHER_NATIVE_LIBDIR` or `CYPHER_SQLCIPHER_MODULE` is omitted for the requested mode.
- Runs all Go tests (`transport`, `transport/book`, `transport/own`, `transport/presentation`, `transport/cmd/cypher-gateway`) with SQLCipher linked.
- Runs all Python conformance suites (`test_reference`, `test_peer_https`, `test_storage`, `test_installations`) against the supplied archive.
- Plain `go -C transport test ./...` without SQLCipher build tags compiles cleanly and passes all non-SQLCipher unit tests while failing closed on any SQLCipher database open (`SQLCipher native build required`).

## 4. Run disposable embedded passkey browser checks (optional)

```sh
CYPHER_SQLCIPHER_MODULE="$prereqs/py-sqlcipher" \
  ./scripts/check-owner-auth "$prereqs/cypher-candidate.tar.gz" \
  "$(command -v bun)" /path/to/playwright/node_modules /path/to/chromium
```
