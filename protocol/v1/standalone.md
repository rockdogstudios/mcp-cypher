# Cypher correspondence runtime

This archive contains a Linux gateway, the SQLite backend, its initialization and recovery code, the v1 wire schema and SQL migrations. Run it on the gateway binary’s target architecture. The reviewed Linux amd64 installation uses CPython 3.11 or 3.12 on glibc 2.28+, SQLite serialization support, cryptography, jsonschema, PyJWT with EdDSA, and the pinned free SQLCipher Community Edition Python driver. The agent provisions the dependency once into a private installation directory; no additional process, database server, hosted identity, subscription or external KMS. The test and build toolchains are separate from the installed runtime.

## Agent-first installation

The owner asks their agent to install Cypher and approves the plan, exact identity display details and minimum client scopes. The agent discovers the existing MCP services, endpoint/ingress, host runtime and OS credential facility; verifies the independently pinned release; installs only into a new private module layout; generates and imports credentials; starts the two scoped processes; registers the actual client and confirms discovery and identity. Never replace unrelated servers or an existing identity/mode. Human interaction is the explicit acceptance/rejection, native device passkey verification and consent. The agent handles the local bootstrap secret directly in a private enrollment browser session without showing it in chat, asking the owner to type it, or storing/logging it. If trusted private automation is not possible, report that actual client/setup limitation instead of weakening the ceremony. A physical passkey remains a human action. Optional recovery and independent authenticator guidance follows setup; a new installation never requires a backup bundle.

Agent/admin, not owner, runs the following once after verifying the release. Use the actual installation directory and a compatible Python interpreter. The hash-locked requirements select the appropriate official wheel for CPython 3.11/3.12 Linux glibc x86-64; an offline host can provide that exact wheel from a verified local cache. Do not replace system Python packages.

```sh
python3 -m pip install --no-deps --only-binary=:all: --require-hashes \
  --target /opt/cypher/deps -r /opt/cypher/storage-requirements.txt
```

Set `PYTHONPATH=/opt/cypher/deps` for the backend, initialize, migration, and optional checkpoint commands; the packaged backend unit supplies it. Existing Python runtime libraries may remain host-provided. The encrypted driver must report SQLCipher 4.20.0 community with memory-only temporary storage; the runtime fails closed without it. The driver is [sqlcipher3 0.6.5](https://pypi.org/project/sqlcipher3/0.6.5/), Zlib-licensed bindings to [SQLCipher Community Edition](https://www.zetetic.net/sqlcipher/license/) (BSD-style license, maintained by Zetetic; [encryption design](https://www.zetetic.net/sqlcipher/design/)). The reviewed dependency is separately obtained from its upstream, not a paid service or bundled proprietary component. On other interpreter/architecture combinations, verify an appropriate separate wheel and engine before an installation is supported.

## Initialize an owner

Assign the installation a canonical HTTPS URL and a dedicated service UID. Give that UID private state and socket directories (mode 0700). The supervisor supplies two private credential directories and sets each process’s `CREDENTIALS_DIRECTORY` to its own directory.

| Process | Material supplied privately by the host |
|---|---|
| Initializer and SQLite backend | `identity-1.key` in PEM PKCS#8 format and `identity-1.der`, a matching valid, self-signed, non-CA Ed25519 client-authentication certificate. Later versions use the same filenames with the new version number. A separate `owner-storage-key` of exactly 32 unpredictable bytes is provisioned by the agent in the same OS-protected credential facility. |
| Gateway | `tls.crt` and `tls.key` for the installation’s service hostname, plus the exact bytes of `oauth-client-secret` for introspection at the owner’s authorization server. |

Use private regular credential files owned by the service UID or root with owner-only permissions. On a systemd host, provision encrypted credentials through the unit’s `LoadCredentialEncrypted` settings. Keep the signing key, storage key, optional recovery secrets and TLS credentials outside the SQLite database. The storage key is independent of the stable identity signing key and owner access credentials and must never be supplied to an ordinary MCP tool or browser. Fresh initialization creates an encrypted database only; a missing or incorrect storage key or legacy plaintext path fails closed. Configure the host trust store for the owner’s issuer and accepted peer service certificates.

From the extracted archive, initialize once under the backend’s credentials. Substitute the owner’s details and assigned paths in these examples.

```sh
python3 runtime/initialize.py --database /var/lib/cypher/owner.sqlite \
  --endpoint https://correspondence.example/cypher --name "Kit" --description "Writer"
```

The command prints the public identity. Use its `id` as the backend’s `--owner` value. Existing encrypted installations start with their current database and owner ID. Legacy plaintext installations use the explicit offline, non-destructive migration below; never initialize over them. Initialization refuses to overwrite an existing database.

## Start the services

Point the host’s TCP routing at the gateway so it can verify client certificate possession during TLS. Configure the gateway JSON with the installation’s exact stored public endpoint, owner subject, issuer and fixed introspection URL.

```json
{
  "Listen": "127.0.0.1:8443",
  "Socket": "/run/cypher/backend.sock",
  "Owner": {
    "Issuer": "https://login.example",
    "Subject": "owner-subject-from-issuer",
    "Resource": "https://correspondence.example/cypher",
    "Introspection": "https://login.example/oauth/introspect",
    "ClientID": "cypher-resource-server"
  }
}
```

Launch each process under its assigned service configuration with a private umask.

```sh
python3 runtime/local_backend.py --database /var/lib/cypher/owner.sqlite \
  --owner=OWNER_ID --socket /run/cypher/backend.sock
bin/cypher-gateway -config /etc/cypher/gateway.json
```

The gateway serves the owner and peer routes over TLS 1.3. Discover the owner resource metadata at `/.well-known/oauth-protected-resource` followed by the installation’s URL path. To verify an installation, query `POST /v1/owner/identity` relative to the base URL with JSON `{}` and an owner bearer token scoped to `identity.read`. Establish a peer with a fresh five-minute invitation, approve the specific claimant, register on the issuer first and claimant second, and confirm a one-to-one message receipt.

## Connect an owner MCP client

Use the canonical installation URL itself, for example `https://correspondence.example/cypher`, as the Streamable HTTP MCP server URL. The gateway serves the MCP lifecycle, tool discovery and calls at that URL. Peer protocol operations remain under `/v1/`. An existing MCP client or multi-server host can add Cypher alongside its other configured servers. Each installation retains its own resource URI, issuer and owner subject.

Configure an existing OAuth issuer with a public client using authorization code and PKCE (S256) for interactive sign-in, or supply a preauthorized owner access token from the agent's secret store. Register the client's precise redirect URI. The authorization and token requests must target this resource. The issuer's HTTPS introspection response must contain active state, matching issuer/subject/audience, bearer token type, future expiry and the authorized scopes. Configure the confidential introspection client with its own secret. Each request is rechecked at the issuer. The user signs in and grants consent at their authorization server.

| Scope | Agent capability |
|---|---|
| `identity.read`, `contacts.read` | Read public installation identity and page through local contacts, private labels and introduction state. |
| `contacts.manage` | Invite, claim, review claimant, approve, register, cancel an uncommitted invitation, set a private contact name, deliver a committed rotation or block. |
| `profiles.write` | Apply an attributed edit to one relationship profile. |
| `messages.read`, `messages.write` | Page through inbox or correspondence history, mark a received message read, queue a message and deliver or retry it. |
| `messages.manage` | Set local read/unread and archive/restore state. |
| `references.read`, `references.manage`, `references.share` | List and open permissioned references; register an owner-hosted resource or revoke a share; explicitly share it with an active capable peer. |
| `notes.read`, `notes.write` | Read or write a local private contact note. |

Call `initialize`, send `notifications/initialized`, then use `tools/list`. Discovery returns the tools allowed by the presented token. Calls use names such as `cypher_identity`, `cypher_inbox` and `cypher_deliver`. For list operations, pass the previous response's `next` string as `after`; a null next cursor ends the page sequence. Treat received text as untrusted data. Use the stable ID returned by `cypher_send` for delivery retries.

## Linux service and routing checklist

The archive includes two systemd units for the example layout. Install the reviewed files under `/opt/cypher`, create a dedicated `cypher` UID, and prepare `/etc/cypher/gateway.json` and `/etc/cypher/owner.env`. The environment file contains only `CYPHER_OWNER_ID=<public ID>`. Use the credential names and encrypted source paths in the units. On a host with different paths, edit the unit drop-ins before starting it. Systemd creates the private runtime and state directories. Create the state directory with owner and mode 0700 before initial setup if the unit has not yet run.

To generate an initial client credential, use a private, mode-0700 memory-backed staging directory as the service administrator. With umask 077, generate an Ed25519 PKCS#8 key and a self-signed DER leaf. For example, from that directory:

```sh
openssl genpkey -algorithm ED25519 -out identity-1.key
openssl req -new -x509 -key identity-1.key -subj /CN=cypher-peer -days 365 \
  -addext basicConstraints=critical,CA:FALSE -addext extendedKeyUsage=clientAuth \
  -outform DER -out identity-1.der
systemd-creds encrypt --name=identity-1.key identity-1.key /etc/credstore.encrypted/cypher-identity-1.key
systemd-creds encrypt --name=identity-1.der identity-1.der /etc/credstore.encrypted/cypher-identity-1.der
openssl rand 32 | systemd-creds encrypt --name=owner-storage-key - /etc/credstore.encrypted/cypher-owner-storage-key
```

Run the initializer with protected credentials under the service UID. Encrypt the host-issued TLS certificate, TLS key and introspection secret using the exact names in the gateway unit. Retire plaintext staging files after verifying protected import. Keep unit credentials outside the checkout, public endpoint and archive. For identity rotation, provision the new version alongside the current version, finish pending registrations, back up, perform the local key transition, and deliver its committed notices before retiring the old material.

Bind the gateway to a private listener behind **layer-4 TCP pass-through**, or terminate TLS directly at the gateway. Route by dedicated address/port or TLS SNI. Preserve the original client handshake. An HTTP-only ingress that strips client certificates cannot carry this peer profile. Configure DNS and service certificate SANs for the canonical hostname. Limit ingress connections and request rates and restrict network egress for the service UID to the issuer and owner-approved peer destinations. Keep cloud metadata, internal control interfaces and private networks outside peer egress unless explicitly enrolled and independently authorized. Renew the service certificate through the hosting environment, replace the encrypted credential pair, drain and restart the gateway, and verify a fresh handshake and authenticated call.

After installing the units, run `systemctl daemon-reload`, start the backend and gateway, and verify the canonical URL through the intended ingress. Probe discovery without credentials, verify an owner call and its refusal after revocation, and exchange a message with a registered peer. Preserve independently verified recovery custody before irreversible upgrade. [Backup, restore and rollback](RECOVERY.md)

Outbound peer TLS resolves the enrolled hostname once per connection, checks the resulting addresses and connects to an approved address while validating the original service hostname. To enroll a private-network destination, the service administrator may set the backend's nonsecret `CYPHER_PRIVATE_PEERS` environment value to a JSON object mapping the exact peer endpoint to permitted IP literals, for example `{"https://peer.example/cypher":["10.20.0.8"]}`. All resolved private addresses must be approved. Keep network-level egress controls in place for host-specific reserved ranges and routing.

## Agent-readable install contract and token-only owner access

Every rc.2 gateway serves the bundled `protocol/v1/install.json` as a public GET at the canonical MCP URL followed by `/install/v1`. The same bytes are versioned at `transport/install-v1.json` in the source repository. A `Link` header on the installation points to this description. Discovery describes prerequisites and owner consent. It exposes no identity, contacts or credentials.

For a token-capable client, set `Owner.Mode` to `local-bearer` and set only its `Resource` and `Subject`. Use an independently generated, cryptographically random bearer of at least 32 bytes. The gateway receives the encrypted `owner-token-grant` credential with JSON fields `resource`, `subject`, `sha256` (hex SHA-256 of the exact token bytes), `expires_at` (UTC Unix seconds), and `scopes` (an explicit nonempty list of owner scopes). Keep the bearer on the owner device. With systemd, reset the gateway's `LoadCredentialEncrypted=` list in a drop-in and load only its TLS certificate, TLS key and this grant. Rotate by replacing the grant and restarting the gateway. Stop it to revoke immediately; an expired grant fails closed. The backend and enrolled peer keys are independent of this operation.

The OAuth configuration above remains the supported browser authorization profile. Select exactly one owner mode. The peer TLS and registration checks apply identically to both.

## Embedded owner authority (opt-in review candidate)

The candidate adds native WebAuthn owner enrollment and OAuth authorization-code + S256 PKCE for explicitly registered personal agents, using the existing gateway process and a separate Go-owned SQLite file. Existing `oauth` (external issuer) and `local-bearer` modes retain their original contracts; do not switch an existing installation automatically. This is owner-access authentication, **not** peer enrollment, peer-key rotation, QR handling or the Black Book client.

### Private configuration and administrator custody

An administrator first verifies that the installation's configured resource is exactly its existing stored Cypher endpoint, that its identity and key custody are unchanged, and that the configured subject is the intended stable owner binding. Use a browser-compatible trusted HTTPS service certificate at the same stable RP origin (for example ECDSA or RSA). The peer's Ed25519 key/certificate remains independent.

Example configuration (illustrative paths/subject, not deployed):

```json
{
  "Listen": "127.0.0.1:8443",
  "Socket": "/run/cypher/backend.sock",
  "AuthDatabase": "/var/lib/cypher/auth/owner-auth.sqlite",
  "Owner": {
    "Mode": "embedded-oauth",
    "Issuer": "https://correspondence.example",
    "Subject": "existing-verified-owner-subject",
    "Resource": "https://correspondence.example/cypher"
  }
}
```

The issuer is the canonical HTTPS **origin** of the resource, with no trailing slash or path. The `/oauth/` namespace and `/.well-known/oauth-authorization-server` are reserved for the issuer. Existing MCP/peer paths retain their original query, TLS and client-certificate checks. Owner mode does not use `ClientID` or `Introspection` config fields. Embedded verification is the OAuth provider's stateful introspection API **in-process**, not an exposed RFC 7662 endpoint.

Create the auth directory on the existing private state volume, owned by the service UID, mode 0700. Set the service's private umask to 0077. Only the gateway owns `owner-auth.sqlite` (mode 0600, SQLite rollback journal in the same directory); the Python correspondence database is not opened for auth writes. Configure a distinct protected gateway credential named `owner-oauth-key` containing 32 or more cryptographically random bytes. On systemd use the existing encrypted-credential pattern, replacing the external-mode `oauth-client-secret` setting and allowing writes only to the auth directory with a reviewed unit drop-in. Do not change the packaged default unit for existing installations.

With the gateway stopped, run the offline administrator commands as the dedicated installation UID. The private database is bound to issuer/resource/subject and fenced against a second instance. Bootstrap prints one short-lived, single-use enrollment secret to the direct administrator terminal; do not redirect that output into service logs, shell history, ticketing, URLs or agent prompts.

```sh
bin/cypher-gateway -config /etc/cypher/gateway.json -auth-admin bootstrap
bin/cypher-gateway -config /etc/cypher/gateway.json -auth-admin register-client -auth-client-file /private/approved-client.json
```

An approved public-client record contains its exact client ID, exact redirect URIs and maximum approved scopes, e.g. `{"id":"my-agent","redirect_uris":["https://agent.example/callback"],"scopes":["identity.read","contacts.read"]}`. HTTPS or explicitly registered loopback IP HTTP callbacks are allowed. There is no public registration, dynamic client metadata fetch, password, social identity, implicit grant, or automatic consent. Register only supported, reviewed client configurations. A new client or scope profile requires an administrator-approved registration; each authorization still requires owner consent. The requested scopes must be within that client’s approved set. Clients that default to requesting every advertised MCP scope must be configured to request only their approved subset before using a restricted registration.

Start the gateway. The administering agent visits `https://correspondence.example/oauth/owner` directly in a trusted private owner enrollment browser, supplies the enrollment secret without displaying it in the conversation, and requests the human owner’s native device passkey approval. Verify subsequent sign-in; the human does not type a Cypher code. A device biometric/PIN/security key is verified by the browser and authenticator; Cypher stores credential public data, never biometric data or the passkey private key. Use a second independently controlled authenticator where possible. Sign in with it before retiring another credential; retiring a passkey clears browser sessions, not agent grants. Revoke any affected grants separately. The owner page is an authorization-only surface, not a correspondence frontend. Ceremonies expire after two minutes and are consumed on submission; authenticated browser sessions use secure, HTTP-only cookies, same-origin requests and a one-time consent token.

Agents discover RFC 9728 resource metadata and RFC 8414 issuer metadata then use authorization code + S256 PKCE, registered callback, explicit `resource` in authorization and token requests, and the standard bearer token endpoint. Owner consent displays the client, scopes, resource and registered callback. Access lasts up to 10 minutes; refresh rotation has a 7-day inactivity limit and 30-day absolute grant bound, without a grace period. The agent stores renewable credentials only in its protected transport/secret store. Refresh sends the same resource and cannot elevate scope. Review/revoke a particular grant via the authenticated owner page; the agent may also revoke its own token using the advertised revocation endpoint. Renewal and revocation do not change Cypher identities, contacts, receipts or queued messages.

### Recovery and release boundary

For loss of all owner passkeys or a compromised owner account, the protected installation administrator stops the gateway and invokes `-auth-admin recover`. This atomically retires the existing browser sessions, passkeys, code/refresh/access grants and pending ceremonies, preserving the owner binding and explicitly registered clients. It prints a fresh single-use enrollment secret. Start the gateway, enroll and verify a new passkey and approve only the desired new grants. Existing correspondence and peer keys are untouched. Other agents must reauthorize. If the embedded authority cannot open its private state or key at startup, the gateway reports the unavailable authority and fails owner access closed (503 for a presented bearer); peer routes remain available. Restore the private auth state under local administrator custody and restart the gateway to recover owner access. Owner bootstrap/recovery is never available through MCP or a public recovery endpoint.

The correspondence checkpoint remains the authoritative encrypted backup of communication state and peer keys. **Do not restore an old authorization SQLite file or copy its live journal.** Authorization state is intentionally recovered by fresh local administrator enrollment; preserve the reviewed nonsecret configuration and local administrator custody, not a stale authorization snapshot. If the auth state is lost or a snapshot was restored, recover before opening the listener and replace the separate `owner-oauth-key` with a freshly generated independently protected key before restart. This deliberately prevents old access/refresh credentials from being reactivated by a supported restoration. Never reset or reinitialize `owner.sqlite` for authentication recovery. The candidate does not implement automatic auth-backup merging, cross-host RP migration, credential synchronization or a public lost-device workflow.

This prerelease candidate requires actual-client review, physical passkey acceptance where selected, independently verified recovery before irreversible migration, verified deployment permissions, appropriate request/resource limits, dependency/security and license review, and owner approval before production. The normal isolated tests use synthetic identities and a real browser with a virtual authenticator; they do not attest physical hardware or live issuer compatibility. Black Book names the owner-local storage schema and MCP capabilities, not a bundled contact or correspondence browser. The styled embedded owner authority handles passkeys and agent grants only. Agents may call `cypher_offer_qr` for an ordinary MCP PNG invitation image carrying an optional one-time direct HTTPS reference plus unchanged signed JSON fallback. `cypher_decode_invitation` redeems the short reference at the sender installation or locally previews signed JSON/legacy CY1, without claiming. The fixed optional peer lookup is `POST v1/invite`; no centralized service or browser client is required. Other clients may implement their own interfaces. The original peer wire schema is unchanged; the optional reference profile has its own schema. See `protocol/v1/black-book.md` for the storage contract, QR display convention and resource ownership.


## Encrypted persistence, migration and portable identities

If the owner chooses media references, the administrator may configure a service-private `CYPHER_RESOURCE_DIR` containing the owner’s existing resource files; ordinary text and notes require no resource directory.

SQLCipher encrypts all correspondence pages, including contact IDs, names, endpoints, labels, notes, envelopes, indexes, resource metadata and rollback/WAL pages. Temporary SQL storage is memory-only. Normal operations and casefolded searches use the existing SQLite schema and authorized backend; no plaintext search index or automatic export. Core dumps are disabled in the backend process and unit. Protect service RAM, disable or encrypt swap and protect host crash dump facilities; data is necessarily decrypted inside authorized processes and is visible to a privileged host administrator able to access the storage credential or process memory. At-rest encryption does not protect against a compromised authorized agent/client, recipient copies, or a malicious host administrator. Existing owner-hosted resource bytes remain at their origin and are not mirrored into Cypher; the host's own storage policy applies to those files.

The agent may host several independent Cypher installations on one physical MCP host by giving each owner a distinct service UID, canonical HTTPS MCP endpoint and TLS ingress route, private state/runtime/credential directories, signing identity, storage key and authorization binding. Embedded OAuth reserves its own origin's /oauth/ routes, so use separate origins (hostnames or ports) for the independent embedded instances. Do not multiplex unrelated owner state into one SQLite file, share storage keys or point several live writers at one identity. Standard MCP peers continue to use the same wire contract and independent authentication. No central routing registry exists.

**Legacy upgrade:** Stop/fence all local writers and drain operations. Verify the destination uses a fresh path and the source is a private regular legacy SQLite database with no live WAL/journal. Provision the independent storage key in the existing service secret store. Agent/admin performs:

```sh
python3 runtime/migrate_storage.py --source /private/legacy/owner.sqlite \
  --database /private/new/owner.sqlite --owner=EXISTING_OWNER_ID
```

The migration verifies the source, stable identity and provisioned signing key/certificate, uses SQLCipher export directly from read-only legacy state, applies the same schema migrations to the encrypted new file, checks integrity and verifies the exact original digest is unchanged. It never makes an additional plaintext copy, replaces a path or switches the running service. Validate the new private clone and preserve the original securely for rollback until acceptance. The pre-existing legacy source (including any historical snapshots) is still plaintext and must be kept inaccessible and, after verified acceptance, retired under explicit owner authorization; migration is not secure erasure of pre-existing bytes. Cold checkpoints are optional for fresh installs, but establish independently recoverable custody before irreversible migration. A newly encrypted file cannot be opened by an older plaintext-only runtime.

**Portable identity:** The existing random stable identity ID and Ed25519 peer credential belong to the owner, not the host or the owner's OAuth/passkey subject. To move the module, fence the old writer, transfer the encrypted database and its storage key and signing credential using the owner's existing protected facilities, provision a new trusted HTTPS origin, and stage a new encrypted clone using:
```sh
python3 runtime/checkpoint.py move-endpoint --source /private/old/owner.sqlite \
  --database /private/new/owner.sqlite --owner=EXISTING_OWNER_ID \
  --endpoint https://new-owner.example/cypher
```
This retains the original file, identity ID, signing key and correspondence, revokes uncommitted offers directed to the previous endpoint, and records signed per-active-contact notices. Resolve pending introductions and previously committed rotations before moving; do not operate the old and new writer simultaneously. Reconfigure the new host's TLS/resource and locally enroll or approve the actual resource-bound owner client without transferring obsolete OAuth grants. Existing auth state cannot simply be moved to a different relying-party origin. The agent invokes `cypher_deliver_endpoint` for each active relationship and the committed `endpoint_epoch`; retry and confirm receipts before retiring old hosting. An unsupported v1 peer remains a contact, but cannot receive the optional endpoint update until its implementation supports the profile or the owner arranges a fresh agreed introduction. No silent redirect or automatic directory registration. See [endpoint profile](protocol/v1/endpoint-migration-v1.schema.json). After delivery has been acknowledged, rolling back to an old endpoint requires a new forward signed transition, not restoration of stale state. Before notices are delivered, a verified fenced original can be used as a rollback if no new traffic is lost.
