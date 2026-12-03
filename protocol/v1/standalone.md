# Cypher personal MCP — native correspondence module

This release runs one native Linux x86-64 gateway per independently owned identity, with an in-process Cypher core, SQLCipher Community 4.20.0, and the existing standards-compatible owner authorization component. Black Book is its **owner-local encrypted storage and scoped MCP operations**, not a contact-management frontend. No central directory, account platform, database server, media service, wallet, new paid hosting or external KMS. The bundled welcome and invite presentation is independent of authorization and peer semantics.

## Agent-driven installation

Owner: **“Install Cypher on my MCP.”** The agent performs the rest after the owner accepts the proposed existing-host layout, public identity details, scopes and cost (zero new service spend). The human uses native device/passkey approval and explicit accept/reject invitations; the agent must not ask them to type Cypher bootstrap/signing/storage/recovery codes or show private keys in conversation.

1. Discover existing MCP connections, service UID, supported host credential facility, canonical HTTPS endpoint, routes and current identity/auth mode. Preserve unrelated connections, routes and services. No automatic identity replacement or auth conversion.
2. Verify the owner-approved immutable release SHA-256 before extraction. Check Linux amd64, glibc 2.38 or newer and OpenSSL 3 (`libcrypto.so.3`), trusted host CA store and TLS certificate with matching hostname. The fresh runtime needs no Python, Go compiler, npm or frontend build. Agent/admin uses the host's existing shell/OpenSSL and protected credentials. A real HTTPS endpoint must preserve the original TLS 1.3 peer client-certificate handshake via direct TLS or layer-4 pass-through (an HTTP-only reverse proxy stripping that handshake is insufficient).
3. Install under a fresh private layout, e.g. /opt/cypher, dedicated unprivileged service UID, private state directory mode 0700. Agent provisions the credentials below using the existing OS-protected secret facility. Never copy them into the repo, agent prompt, public artifact or logs.
4. If fresh, use the single native setup command below; it creates encrypted state, config and the approved client enrollment without replacing existing services. If existing, read the **Migration/rollback** section; never initialize over or replace an existing database.
5. Configure one owner authorization mode and the exact resource. Agent privately enrolls the reviewed client (or retains the previous mode/identity), then starts the module and adds its canonical URL as a new named Streamable HTTP MCP connection. Verify identity, scoped discovery, and unrelated connections. Native owner device consent remains explicit.
6. Return the welcome image (optional local presentation only) and a concise result. Demonstrate a fresh private invitation, explicit claim, exact issuer review and approval, reciprocal registration (issuer first, claimant second), two-way delivery. Optional independent authenticator/recovery guidance follows; do not require a new backup bundle for a fresh install.

## Three separate credentials and stable identity

The peer identity has a random stable ID and versioned Ed25519 signing credential. Owner access credential rotation or a passkey change does not change it. The separate 32-byte storage key never enters an OAuth, MCP or peer request. Multiple users on one physical host have **separate** dedicated UID, credentials, encrypted database, canonical HTTPS endpoint and owner grant. Embedded OAuth uses the resource origin and reserves its /oauth/ namespace, so choose distinct HTTPS origins (hostnames or ports) for independent embedded authorities. No shared owner keys/databases or directory.

| Credential in service-private `CREDENTIALS_DIRECTORY` | Purpose |
|---|---|
| `identity-1.key` / `identity-1.der`, later versioned pairs | Ed25519 PEM PKCS#8 + matching self-signed non-CA client-auth DER leaf, for peer identity and signatures |
| `owner-storage-key` | Exactly 32 cryptographically random bytes, independent database key |
| `tls.crt` / `tls.key` | Host-issued trusted HTTPS service chain and matching browser-compatible ECDSA/RSA key |
| `owner-oauth-key` | Embedded owner authority only, random >=32 bytes |
| `oauth-client-secret` OR `owner-token-grant` | Existing external OAuth introspection OR local bearer mode only, not both |

The agent generates fresh material with existing protected OS facilities. Example **agent/admin commands** under a private mode-0700 memory-backed staging directory with umask 077, never human copy/paste:

```sh
openssl genpkey -algorithm ED25519 -out identity-1.key
openssl req -new -x509 -key identity-1.key -subj /CN=cypher-peer -days 365 \\
  -addext basicConstraints=critical,CA:FALSE -addext extendedKeyUsage=clientAuth \\
  -outform DER -out identity-1.der
openssl rand 32 | systemd-creds encrypt --name=owner-storage-key - /etc/credstore.encrypted/cypher-owner-storage-key
openssl rand 32 | systemd-creds encrypt --name=owner-oauth-key - /etc/credstore.encrypted/cypher-owner-oauth-key
```

Import the versioned peer and hostname TLS credential pair through the same encrypted service manager, using the exact names in the unit. Decrypt only into supervisor-managed private credentials. A disposable test can use private regular files under its own isolated UID instead. Retire staging material after verifying protected import. Never generate replacements for an existing identity or storage key merely to install.

## Fast path — agent prepares a compatible existing host

After owner approval and host-protected credentials have been provisioned, the agent writes one **nonsecret** reviewed manifest. Real paths, hostname, listen port, actual client callback, and exact granted scopes come from the existing host/client. Use a new state directory under a private service-owned parent. For native passkeys the bootstrap destination is a new file in a private owner-service tmpfs directory (e.g. agent-created /run staging); the secret never appears in command output.

```json
{
  "state_dir": "/private/cypher/new-owner",
  "listen": "127.0.0.1:8443",
  "name": "Kit",
  "description": "Writer",
  "owner": {
    "Mode": "embedded-oauth",
    "Issuer": "https://correspondence.example",
    "Subject": "stable-owner-binding",
    "Resource": "https://correspondence.example/cypher"
  },
  "client": {
    "id": "my-agent",
    "redirect_uris": ["https://agent.example/callback"],
    "scopes": ["identity.read","contacts.read","contacts.manage","messages.read","messages.write"]
  },
  "bootstrap_file": "/run/private-enrollment/bootstrap"
}
```

```sh
bin/cypher-gateway -setup /private/approved-install.json
# With the same protected credentials, start using the returned config path:
bin/cypher-gateway -config /private/cypher/new-owner/gateway.json
```

The first command validates TLS, initializes encrypted state and identity, registers the client, and writes its short-lived bootstrap secret only to the specified private tmpfs file. It atomically publishes one new private layout, returns public identity and config path only, refuses existing paths, and never starts/replaces unrelated services or modifies DNS. Agent uses protected browser automation to fill the enrollment field from that file, erases the file after enrollment, and the human approves native device/passkey and client consent. Verify identity and tools; add the named MCP connection alongside existing ones. The helper can also prepare an external-OAuth or local-bearer installation where already approved; omit client/bootstrap and supply the corresponding protected grant credential. Do not use this fresh setup to migrate an established identity. Validate actual host permissions, endpoint and credential facility first; no installation on an unsupported host. The ~2-minute compatible-host target is a UX goal, not a claim about every agent or authorization wait.

The more granular commands below remain for existing-state migration, recovery and diagnostics; the agent does not normally hand them to the human.

## Initialize and configure

Once, for a new owner, with private credentials supplied by the supervisor:

```sh
bin/cypher-gateway -storage-admin initialize --database /var/lib/cypher/owner.sqlite \\
  --endpoint https://correspondence.example/cypher --name "Kit" --description "Writer"
```

The command creates only an encrypted database and prints public identity JSON. Use its stable `id` as `OwnerID`. Initialization refuses an existing destination. The private service directory must already exist. The example below uses native passkey owner authorization:

```json
{
  "Listen": "127.0.0.1:8443",
  "Database": "/var/lib/cypher/owner.sqlite",
  "OwnerID": "EXISTING_OR_NEW_PUBLIC_ID",
  "AuthDatabase": "/var/lib/cypher/auth/owner-auth.sqlite",
  "Owner": {
    "Mode": "embedded-oauth",
    "Issuer": "https://correspondence.example",
    "Subject": "stable-owner-binding",
    "Resource": "https://correspondence.example/cypher"
  }
}
```

The stored endpoint must equal Resource. Create the private auth directory under the service UID, mode 0700. The issuer is the exact resource HTTPS origin (including an explicit port if used), not its /cypher path. The shared auth DB contains only owner authorization state and is not the Black Book. Keep it distinct from the encrypted correspondence file and its credential. Do not use the older Socket config for the native core.

While service is stopped, the administering agent runs the built-in offline admin commands:
```sh
bin/cypher-gateway -config /etc/cypher/gateway.json -auth-admin bootstrap
bin/cypher-gateway -config /etc/cypher/gateway.json -auth-admin register-client -auth-client-file /private/approved-client.json
```
Use a reviewed exact public client record, example shape (actual registered callback required):
```json
{"id":"my-agent","redirect_uris":["https://agent.example/callback"],"scopes":["identity.read","contacts.read","contacts.manage","messages.read","messages.write","notes.read","notes.write"]}
```
The agent handles the short-lived single-use bootstrap secret in a private enrollment browser session at the issuer's `/oauth/owner` (never expose it in chat, logs, URLs, history, or require the human to type it). Start the service and the human approves the device passkey enrollment/sign-in and displayed client scope grant. An actual physical passkey needs its genuine human interaction. If private browser automation or client enrollment is unavailable, report the exact limitation rather than bypass the ceremony. The styled authorization UI does not expose correspondence. The native client must support Streamable HTTP MCP 2025-11-25, static registration, exact callback, authorization code + S256 PKCE, resource and approved scope selection, and protected renewable credential storage. A client requesting every advertised scope must be configured to request only the owner-approved set; no silent widening. No DCR or social provider. Access up to 10 minutes; refresh rotation 7-day inactivity and 30-day absolute grant bound. Owner may revoke individual grants; credentials remain separate from the identity.

**Existing modes:** Keep the existing issuer or local bearer mode where applicable. External `Owner` uses `Issuer`, `Subject`, `Resource`, `Introspection` fixed HTTPS URL and `ClientID` with an `oauth-client-secret` credential. Introspection must confirm exact issuer, owner, audience, bearer type, active state, future expiry and scopes each request. Token capable clients may instead use `Owner.Mode="local-bearer"`, `Resource`, `Subject`, and `owner-token-grant` JSON: resource, subject, SHA-256 hex of exact high-entropy token bytes, expires_at Unix seconds and explicit scopes. Keep bearer in the authorized client's protected credential store. For both modes use a reviewed systemd drop-in replacing `owner-oauth-key` with the correct credential, preserving TLS, identity and storage credentials. Never default to bearer merely because a passkey client could not enroll.

Start the one native service:
```sh
bin/cypher-gateway -config /etc/cypher/gateway.json
```
The packaged systemd unit is an embedded-mode example. Adapt instance names and private paths to the existing host, configure its TLS ingress and only the intended resource. No external TCP DB or backend socket. Keep private-network egress gated; for explicitly enrolled private peer endpoints only the service administrator may set `CYPHER_PRIVATE_PEERS` to JSON mapping each exact canonical peer base to an **array** of approved IP literals, for example `{"https://peer.example/cypher":["10.20.0.8"]}` (not a string value). For disposable loopback tests use the exact synthetic peer URL and `["127.0.0.1"]`. Invalid shape/address fails startup with the configuration error; validate once and restart only this module to change the policy before consent. The core resolves once per connection, verifies every address against the policy, validates the original HTTPS hostname, sends no bearer on peer routes and follows no redirects. Host-level egress/ingress/resource limits, encrypted/no swap, protected crash-dump facilities and renewal are deployment responsibilities.

## Connect and verify

The MCP server URL is the canonical base, e.g. `https://correspondence.example/cypher`. The public nonpersonal install contract is `GET <base>/install/v1`; the owner metadata is `/.well-known/oauth-protected-resource/cypher` and embedded issuer discovery `/.well-known/oauth-authorization-server`. Connect alongside existing services, not instead of them. Call initialize, notifications/initialized, tools/list and cypher_identity to verify the exact owner and scopes. See [Black Book](protocol/v1/black-book.md) and [wire schemas](protocol/v1/wire.schema.json). Show the owner a fresh code by calling `cypher_offer_qr` (ordinary PNG image, signed JSON fallback), preview only at deliberate recipient request, then claim only after their consent. Issuer explicitly approves exact claimant; issuer register then claimant register. For rejection, do not claim; the issuer may explicitly cancel the offer. No contact is created by preview or refusal.

`cypher_contacts`, `cypher_messages` and `cypher_inbox` provide paged history, owner-local labels/search and read/archive state. Private notes are local only; scoped tools enforce permission. Optional owner-hosted media references use a private `CYPHER_RESOURCE_DIR` with existing files mode 0600 in directory mode 0700. Only descriptor and authorized requested bytes travel; no central media store. The origin host remains responsible for at-rest protection of its own existing media files.

## Privacy and optional stronger recovery

SQLCipher encrypts all database pages, indexes, journals and WAL; temporary SQL storage is memory-only, no automatic plaintext export or logging of contact-bearing content. A missing/wrong storage key or old plaintext DB fails closed. Process RAM necessarily contains decrypted authorized data: a privileged host administrator with credential/process access or an authorized agent can read it, as may a recipient who has received data. Encryption at rest does not undo already delivered copies. Keep protected host RAM/swap/dumps, current TLS certificates and access scopes. The separate owner auth database never contains contact data; identity/peer cryptography and storage keys are not owner passkeys.

Optional stronger security: add another independently controlled passkey/security key; verify it before retiring the first. No mandatory fresh-install backup bundle. Owner-controlled storage/signing-key recovery can use existing recoverable custody or the optional cold checkpoint in [RECOVERY.md](RECOVERY.md). If all passkeys are lost, agent with legitimate installation administrator custody stops service, runs `-auth-admin recover`, privately handles new enrollment and obtains owner's device approval; grants revoked, identity and correspondence unchanged. Do not restore old auth snapshot/old grants. A host-only encrypted key file is not an off-host recovery plan.

## Migration and rollback (offline, owner-approved only)

From legacy plaintext RC.2/RC.3, first fence the old writer and check no live journal/WAL, verify genuine independently recoverable custody before irreversible migration, retain the original database byte-for-byte and old binary/config. Use the packaged optional cold-admin adapter, which requires CPython 3.11/3.12, cryptography/jsonschema/PyJWT/SQLite serialization, and the pinned `storage-requirements.txt` (install only into a private dependency directory):
```sh
python3 -m pip install --no-deps --only-binary=:all: --require-hashes --target /private/deps -r storage-requirements.txt
PYTHONPATH=/private/deps python3 runtime/migrate_storage.py --source /private/old/owner.sqlite \\
  --database /private/new/owner.sqlite --owner=EXISTING_ID
```
The agent supplies protected current signing material and a new separate storage credential, does not copy plaintext, verifies integrity and unchanged source digest. Existing encrypted Phase 1 databases are compatible with the native core: fence, make a private encrypted stage clone with the original storage key, verify integrity and same identity. Keep old files and service units until acceptance. Drain or cancel uncommitted invitations before switching core implementations (signed one-time reference bytes are implementation-generated); finish pending registration and deliver committed rotations. Native.4 opens the staged encrypted clone and transactionally upgrades its former 300-second invitation CHECK constraint; historical deadlines and redemption state are retained. New offers have a fixed 3600-second lifetime. Updated peers accept earlier 300-second signed offers only until their original deadline; pre-native.4 validators require an upgrade to accept new one-hour offers. Roll back using the untouched pre-upgrade clone, not the modified database. Do not open the old and new writer simultaneously. Update resource-bound owner access only if host/mode actually changes. Existing plaintext source remains plaintext and must be protected until separately authorized retirement; migration cannot erase historical copies.

Portable identity: for approved relocation to a new canonical HTTPS endpoint, retain the same encrypted state, storage key and versioned signing credential under owner-controlled custody. Use the stopped native/legacy installation's offline adapter:
```sh
PYTHONPATH=/private/deps python3 runtime/checkpoint.py move-endpoint --source /private/old/owner.sqlite \\
  --database /private/new/owner.sqlite --owner=EXISTING_ID --endpoint https://new-owner.example/cypher
```
A new encrypted clone preserves ID and contacts, records signed monotonic per-contact endpoint notices and revokes old uncommitted offers. Configure the new origin/TLS/resource and authorize the new owner client where required, no old RP-bound grants reused. Agent delivers `cypher_deliver_endpoint` for each committed relationship/epoch; retry idempotently until acknowledged. Unsupported peers retain the existing v1 record and need the optional [endpoint profile](protocol/v1/endpoint-migration-v1.schema.json) or explicit new mutual introduction. No central registry/redirects. Before any notice is delivered, rollback to the fenced original only if no traffic is lost. After peers acknowledge a move, use a new forward signed transition, never stale state. Preserve old runtime, config and source; no destructive automated cutover.

## Presentation — small local style, separate core

The accepted full-header Cypher card is the default invite. Its logo, wordmark and architectural palette are pre-rendered, QR uses deterministic correction M with protected geometry and uninterrupted quiet zone. No central overlay. The native process overwrites the entire reserved QR field; no styling can obstruct the data. Optional local `Presentation` config path in gateway JSON points to an ordinary `presentation/style.example.json`-shaped file. Private installation-local relative PNG filenames (975×2000) may supply custom invite and welcome artwork, e.g. export the included editable SVGs with your own typography, art and palette. QR palette must be light background and both dark colors >=10:1 contrast. No dynamic fonts, network assets, paid generator or theme framework. Invalid custom style falls back to the accepted default without changing protocol or auth. Agent may display welcome once verified:
```sh
bin/cypher-gateway -welcome > welcome.png
# Or: bin/cypher-gateway -welcome -style /private/style.json > welcome.png
```
Welcome contains no invitation or private owner data. QR images are private, fresh one-hour one-use references; save only consumed/revoked synthetic previews for review.

## Build/review boundary

The native core is in `transport/book`, presentation in `transport/presentation`, and owner authorization remains a separate reviewed component in `transport/own`. Peer wire v1 and the additive reference/endpoint schemas are unchanged. Engine source: hash-pinned SQLCipher 4.20.0 Community amalgamation from sqlcipher3 0.6.5 sdist; the build uses mainstream go-sqlite3 v1.14.53 with a narrow first-operation callback patch (no cryptography changes), JSON Schema validation and existing OAuth/WebAuthn/MCP libraries. License notices included. Build on Linux using the pinned Go toolchain/module cache, C compiler, libc and OpenSSL development library; `CYPHER_SQLCIPHER_SOURCE` points to the exact upstream sdist (SHA-256 368a77f1bc8f6a5b88a7b0774bcf681dc8127511948727a359223629efd9d634), then `scripts/build-correspondence /new/release.tar.gz`. The packaged binary is the normal install path. Actual independent installation/consent interoperability, client rendering and host-specific prerequisites remain explicit release gates.


## If you do not yet have a personal MCP host (optional)

No additional hosting is needed when the owner has a compatible existing host. If none exists, the agent can help plan a small self-managed Linux VPS with root/admin custody, current Linux amd64/glibc 2.38+ and OpenSSL 3, trusted DNS/TLS, direct TLS ingress, private state and service credentials, then install Cypher itself as a personal MCP module and configure the agent connection. A new host requires separate provisioning time and payment approval; do not include it in the compatible-host installation target.

Optional owner-provided [Hostinger referral link](https://www.hostinger.com?REFERRALCODE=NRUBINFOLKJM): the referrer may receive a reward; this is optional, with no guaranteed discount. As checked December 3, 2026, the official [Linux VPS pricing](https://www.hostinger.com/vps/linux-hosting) advertised KVM 1 at US$6.49/month equivalent, $155.76 paid upfront for 24 months, then $11.99/month equivalent ($287.76 for 24 months), before applicable taxes/extras; 1 vCPU, 4 GB RAM, 50 GB storage. Verify the region, selected OS, exact term, checkout total, renewals, domain/TLS needs and any extras before approving. This is an example, not a mandatory provider or a Cypher subscription. Do not purchase, register a domain or add a paid service without separate explicit user approval. The agent can reuse a compatible owner-controlled alternative.
