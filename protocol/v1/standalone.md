# Cypher correspondence runtime

This archive contains a Linux gateway, the SQLite backend, its initialization and recovery code, the v1 wire schema and SQL migrations. Run it on the gateway binary’s target architecture. The host supplies Python 3.11 or newer with SQLite serialization support, cryptography, jsonschema and PyJWT with EdDSA support. The test and build toolchains are separate from the installed runtime.

## Initialize an owner

Assign the installation a canonical HTTPS URL and a dedicated service UID. Give that UID private state and socket directories (mode 0700). The supervisor supplies two private credential directories and sets each process’s `CREDENTIALS_DIRECTORY` to its own directory.

| Process | Material supplied privately by the host |
|---|---|
| Initializer and SQLite backend | `identity-1.key` in PEM PKCS#8 format and `identity-1.der`, a matching valid, self-signed, non-CA Ed25519 client-authentication certificate. Later versions use the same filenames with the new version number. |
| Gateway | `tls.crt` and `tls.key` for the installation’s service hostname, plus the exact bytes of `oauth-client-secret` for introspection at the owner’s authorization server. |

Use private regular credential files owned by the service UID or root with owner-only permissions. On a systemd host, provision encrypted credentials through the unit’s `LoadCredentialEncrypted` settings. Keep the signing key, recovery secrets and TLS credentials outside the SQLite database. Configure the host trust store for the owner’s issuer and accepted peer service certificates.

From the extracted archive, initialize once under the backend’s credentials. Substitute the owner’s details and assigned paths in these examples.

```sh
python3 runtime/initialize.py --database /var/lib/cypher/owner.sqlite \
  --endpoint https://correspondence.example/cypher --name "Kit" --description "Writer"
```

The command prints the public identity. Use its `id` as the backend’s `--owner` value. Existing installations start with their current database and owner ID. Initialization refuses to overwrite an existing database.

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

The gateway serves the owner and peer routes over TLS 1.3. Discover the owner resource metadata at `/.well-known/oauth-protected-resource` followed by the installation’s URL path. To verify an installation, query `POST /v1/owner/identity` relative to the base URL with JSON `{}` and an owner bearer token scoped to `identity.read`. Establish a peer with a fresh five-minute invitation, approve the specific claimant, complete reciprocal registration and confirm a one-to-one message receipt.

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
```

Run the initializer with protected credentials under the service UID. Encrypt the host-issued TLS certificate, TLS key and introspection secret using the exact names in the gateway unit. Retire plaintext staging files after verifying protected import. Keep unit credentials outside the checkout, public endpoint and archive. For identity rotation, provision the new version alongside the current version, finish pending registrations, back up, perform the local key transition, and deliver its committed notices before retiring the old material.

Bind the gateway to a private listener behind **layer-4 TCP pass-through**, or terminate TLS directly at the gateway. Route by dedicated address/port or TLS SNI. Preserve the original client handshake. An HTTP-only ingress that strips client certificates cannot carry this peer profile. Configure DNS and service certificate SANs for the canonical hostname. Limit ingress connections and request rates and restrict network egress for the service UID to the issuer and owner-approved peer destinations. Keep cloud metadata, internal control interfaces and private networks outside peer egress unless explicitly enrolled and independently authorized. Renew the service certificate through the hosting environment, replace the encrypted credential pair, drain and restart the gateway, and verify a fresh handshake and authenticated call.

After installing the units, run `systemctl daemon-reload`, start the backend and gateway, and verify the canonical URL through the intended ingress. Probe discovery without credentials, verify an owner call and its refusal after revocation, and exchange a message with a registered peer. Preserve a verified recovery checkpoint before upgrade. [Backup, restore and rollback](RECOVERY.md)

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

Start the gateway. Visit `https://correspondence.example/oauth/owner` directly to use the enrollment secret, register a passkey and complete a subsequent sign-in. A device biometric/PIN/security key is verified by the browser and authenticator; Cypher stores credential public data, never biometric data or the passkey private key. Use a second independently controlled authenticator where possible. Sign in with it before retiring another credential; retiring a passkey clears browser sessions, not agent grants. Revoke any affected grants separately. The owner page is an authorization-only surface, not a correspondence frontend. Ceremonies expire after two minutes and are consumed on submission; authenticated browser sessions use secure, HTTP-only cookies, same-origin requests and a one-time consent token.

Agents discover RFC 9728 resource metadata and RFC 8414 issuer metadata then use authorization code + S256 PKCE, registered callback, explicit `resource` in authorization and token requests, and the standard bearer token endpoint. Owner consent displays the client, scopes, resource and registered callback. Access lasts up to 10 minutes; refresh rotation has a 7-day inactivity limit and 30-day absolute grant bound, without a grace period. The agent stores renewable credentials only in its protected transport/secret store. Refresh sends the same resource and cannot elevate scope. Review/revoke a particular grant via the authenticated owner page; the agent may also revoke its own token using the advertised revocation endpoint. Renewal and revocation do not change Cypher identities, contacts, receipts or queued messages.

### Recovery and release boundary

For loss of all owner passkeys or a compromised owner account, the protected installation administrator stops the gateway and invokes `-auth-admin recover`. This atomically retires the existing browser sessions, passkeys, code/refresh/access grants and pending ceremonies, preserving the owner binding and explicitly registered clients. It prints a fresh single-use enrollment secret. Start the gateway, enroll and verify a new passkey and approve only the desired new grants. Existing correspondence and peer keys are untouched. Other agents must reauthorize. If the embedded authority cannot open its private state or key at startup, the gateway reports the unavailable authority and fails owner access closed (503 for a presented bearer); peer routes remain available. Restore the private auth state under local administrator custody and restart the gateway to recover owner access. Owner bootstrap/recovery is never available through MCP or a public recovery endpoint.

The correspondence checkpoint remains the authoritative encrypted backup of communication state and peer keys. **Do not restore an old authorization SQLite file or copy its live journal.** Authorization state is intentionally recovered by fresh local administrator enrollment; preserve the reviewed nonsecret configuration and local administrator custody, not a stale authorization snapshot. If the auth state is lost or a snapshot was restored, recover before opening the listener and replace the separate `owner-oauth-key` with a freshly generated independently protected key before restart. This deliberately prevents old access/refresh credentials from being reactivated by a supported restoration. Never reset or reinitialize `owner.sqlite` for authentication recovery. The candidate does not implement automatic auth-backup merging, cross-host RP migration, credential synchronization or a public lost-device workflow.

This prerelease candidate requires actual-client review, independent physical passkey/recovery acceptance, verified deployment permissions, appropriate request/resource limits, dependency/security and license review, and owner approval before production. The normal isolated tests use synthetic identities and a real browser with a virtual authenticator; they do not attest physical hardware or live issuer compatibility. Black Book names the owner-local storage schema and MCP capabilities, not a bundled contact or correspondence browser. The styled embedded owner authority handles passkeys and agent grants only. Agents may call `cypher_offer_qr` for an ordinary MCP PNG invitation image carrying an optional one-time direct HTTPS reference plus unchanged signed JSON fallback. `cypher_decode_invitation` redeems the short reference at the sender installation or locally previews signed JSON/legacy CY1, without claiming. The fixed optional peer lookup is `POST v1/invite`; no centralized service or browser client is required. Other clients may implement their own interfaces. The original peer wire schema is unchanged; the optional reference profile has its own schema. See `protocol/v1/black-book.md` for the storage contract, QR display convention and resource ownership.
