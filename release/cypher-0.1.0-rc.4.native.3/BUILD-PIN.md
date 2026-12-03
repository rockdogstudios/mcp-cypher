# Native Cypher RC.4.3 reproducible release

- Source implementation commit: `60b849ca3a883e5e944cbac9feeec0add9cd64ac`
- Version: `0.1.0-rc.4.native.3`
- Archive `cypher-0.1.0-rc.4.native.3-linux-amd64.tar.gz`: 10,023,773 bytes, SHA-256 `348e2ff24c0aa97c6ff893f6e578f4ab8001b83b9fc0234a31bfc0455c1e8a9e`
- Two complete deterministic builds compared byte-identical.
- Binary ABI: Linux x86-64, GLIBC_2.38 minimum, libcrypto.so.3 plus libc/libm/loader. No resident Python, extra DB or separate auth service for fresh native runtime.
- SQLCipher Community 4.20.0 source pin: official sqlcipher3 0.6.5 sdist SHA-256 `368a77f1bc8f6a5b88a7b0774bcf681dc8127511948727a359223629efd9d634`. Pinned Go 1.27.4 module dependencies and the reviewed build-only first-operation go-sqlite3 callback are in source; no crypto changes. See package license notices and README.
- Accepted header QR base art is identical to 4a3ad60; core wire schema unchanged. Optional endpoint migration remains additive. Default storage encryption and independent service-managed credentials; read-only cold legacy migration and optional checkpoint retained. Existing installation identity and owner mode retained, no central service.
- Exact package ordinary suite: 28 tests, 26 passed, 2 optional skipped; exact virtual-passkey owner lifecycle passed separately. Exact source Go gateway/book/owner tests passed, including malformed private policy startup guard. Default/custom received cards decoded at actual phone/conversation sizes; testing synthetic only.
- Three final same-host runs: compressed archive -47.8%, process count -50%, idle combined RSS -45.5%, CPU -40.7%, median queue+delivery -39.1%, storage-backed search median -13.3% versus independently accepted Phase 1. No claim about real human/device or 10× install speed.
- The artifact is a prerelease. Use the owner-approved independent exact-pin acceptance and existing-host deployment/rollback gates before public cutover.
