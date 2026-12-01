# Hosting an independent Cypher installation

The Go gateway terminates TLS for one installation. A private Unix socket connects it to the SQLite implementation. An owner’s existing OAuth authorization server authenticates their agent. There is no central identity service.

## External routing

Configure one canonical HTTPS base URL on the owner’s domain. Route TCP to the Go listener so the gateway receives the original TLS handshake. A TCP pass-through load balancer can preserve the handshake. An HTTP reverse proxy that terminates the client connection requires a different authenticated transport design. The gateway implements HTTP/1.1 over TLS 1.3, disables session tickets and accepts an optional client certificate on that one listener. It checks the HTTP authority against its configured public authority. Queries, encoded path aliases and unknown operations are rejected.

| Request relative to the base | Authority |
|---|---|
| `POST /v1/claims`, `POST /v1/rotations` | The service presents its TLS certificate. The SQLite backend validates the signed claim or both rotation proofs before changing local state. |
| `POST /v1/registrations`, `/v1/profiles`, `/v1/messages` | The TLS handshake proves possession of the client key. The gateway checks the signed leaf, validity and client usage. The backend matches the exact leaf from that handshake against the stored relationship certificate and checks the current peer key and relationship state before committing. |
| `POST` to the base URL | Owner MCP over Streamable HTTP. Initialization negotiates 2025-11-25. Tool discovery and calls are limited to the verified grants. |
| `POST /v1/owner/<operation>` | This installation’s owner bearer token, verified by HTTPS introspection on each request. Each operation has its own required scope. |
| `GET /.well-known/oauth-protected-resource/<installation-path>` on the public origin | Public discovery gives the canonical resource, authorization server and scopes. It contains no owner, contact or message data. |

The gateway constructs a fresh request to the private socket. Only the gateway can supply the peer-certificate assertion to that listener. Run both processes under one dedicated service UID, with a private socket directory owned by that UID. The backend binds a local socket only. Outbound delivery obtains the destination from an owner-consented relationship, verifies the service certificate for that hostname, uses the current client credential where required and processes only the fixed route’s response. A failed request leaves the outbound message queued. [Gateway](../../transport/gateway.go) · [SQLite backend](../../conformance/local_backend.py) · [Outbound peer delivery](../../conformance/outgoing.py)

## Owner credentials

Configure the trusted issuer, fixed HTTPS introspection URL, canonical resource URI, permitted owner subject and client ID out of band. The client secret comes from the service credential store. Configure the issuer to authenticate its owner and issue this resource’s bearer access tokens with explicit expiration, token type, issuer, subject, audience and space-separated scopes. This adapter accepts bearer tokens. Sender-constrained tokens require their own proof verifier. Introspection uses TLS and client authentication. A revoked or expired token, mismatched subject or audience, and a missing grant all fail closed. An unavailable issuer returns a temporary service error. Owner REST and MCP operations share a single scope registry and the same private backend. [Token introspection](https://www.rfc-editor.org/rfc/rfc7662.html) · [MCP authorization](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization) · [Owner verifier](../../transport/owner.go)

| Scope | Owner operations |
|---|---|
| `identity.read` | Read this installation’s public identity. |
| `contacts.read`, `messages.read`, `notes.read` | List contacts, page through inbound messages, mark a message read, or read a private note according to the granted scope. |
| `contacts.manage` | Issue an offer, claim a privately received offer, read its pending claimant, approve that exact claimant, send or retry registration, deliver a committed key rotation, or block a relationship. |
| `messages.write` | Queue a message or deliver a specific queued message. The installation checks its peer’s acknowledgment against that message before clearing the outbox. |
| `profiles.write` | Propose or confirm this owner's attributed shared-profile change, using its event ID and base revision. |
| `notes.write` | Store a note in the owner’s SQLite database. |

Owner control of key creation, restore and recovery secrets remains local. Token values, signing keys and note contents stay out of logs. Apply rate limits and issuer availability controls at the hosting boundary. Requests from untrusted peers must not trigger automatic outbound connections to unreviewed addresses. Configure the installation's permitted egress for its verified issuer and owner-approved peer destinations.

## Host configuration and encrypted credentials

Build the standalone Linux archive with `./scripts/build-correspondence /path/to/cypher-correspondence.tar.gz` and extract it on the intended host. The archive includes the gateway binary, Python runtime and database/wire schemas. Its README documents host dependencies and first initialization. [Standalone installation guide](standalone.md) Supply the gateway with a nonsecret JSON configuration. Each installation has its own addresses and owner subject.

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

The listen address above illustrates a host behind TCP pass-through. Use the host’s assigned address. Set up a private SQLite volume and runtime directory. For a new owner, run the packaged initializer after provisioning the identity credential. Existing owners retain their database and identity. Its stored identity endpoint must match the gateway resource. In each process’s service unit, configure `User=` for the installation UID and `UMask=0077`. Have the supervisor materialize only the named credentials for that process.

| Process | Credential names in its private runtime directory |
|---|---|
| Gateway | `tls.crt` (PEM service chain), `tls.key` (matching PEM private key), `oauth-client-secret` (exact bytes, without an appended line break). |
| SQLite backend | `identity-<version>.key` (PEM Ed25519 PKCS#8) and `identity-<version>.der` (matching DER client leaf). Stage the next version before committing a rotation. |

On a systemd host, encrypt each named credential with `systemd-creds encrypt` through a protected input stream, using the host’s chosen host-key or TPM policy. Store the encrypted artifacts outside the repository. Configure `LoadCredentialEncrypted=<name>:<encrypted-file>` on the corresponding unit. The service manager supplies `CREDENTIALS_DIRECTORY` and decrypts the credential for that unit at activation. The applications read private regular files, check ownership and permissions, and reject links. Outbound TLS loads its private key through an anonymous memory descriptor. A container host needs an equivalent encrypted secret store and compatible private runtime mount. [systemd execution and credentials](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html) · [Credential reader](../../transport/credentials_linux.go)

Start the backend using `python3 runtime/local_backend.py --database <existing-owner.sqlite> --owner=<stable-identity-id> --socket <private-socket>`. Start the gateway using `bin/cypher-gateway -config <host-config.json>`. The target host needs the runtime Python dependencies listed in the archive. Go is required on the build host. The gateway reads its service key and introspection secret at startup. For renewal, provision the replacement pair, drain and restart the gateway, then verify its certificate and an authorized request. The backend reads the identity credential corresponding to the durable key version on each outbound operation. Long-lived backups need an independently held vault key, recovery passphrase and trusted latest checkpoint digest. [Owner recovery](key-lifecycle.md)

## Interoperability evidence

Run `./scripts/check-readiness` on Linux with Bubblewrap and systemd-creds. Tests build and extract the standalone bundle, then start its gateway executable, SQLite backend and disposable HTTPS introspection authority. A separate Go executable owns its own keys, public HTTPS service, signing and verification code, registration state, profiles, private note, inbox and outbox. The Go fixture uses the published JSON schema and maintains its own local state file. It implements one relationship for conformance testing.

Each implementation takes a turn as issuer. The tests exercise a five-minute invitation, claim retry, explicit approval, reciprocal registration, attributed profile changes in both directions, private note isolation, bilateral message delivery and duplicate receipts. Both peers rotate keys. The older client credential is denied. The independent peer restarts and the SQLite peer restores an encrypted checkpoint containing a queued message before delivery resumes. Blocking closes the relationship. A separate test round-trips a synthetic named credential through host-key encryption and verifies rejection with the wrong name and key. The readiness entry point supplies a disposable machine identity and host key inside an offline namespace.

The local test uses separate, disposable service certificates and a test authorization server. Public DNS and TCP pass-through, the owner's actual issuer/client registration, host secret provisioning and renewal, backup custody, and deployment approval still require verification on the chosen host. Background retry scheduling and site-specific operational controls remain rollout work. See the release record for tested client modes. [Cross-implementation scenarios](../../conformance/test_installations.py) · [Independent Go peer](../../conformance/gopair/main.go) · [Readiness entry point](../../scripts/check-readiness)

The versioned agent-readable installation contract is available at `GET <MCP base>/install/v1` and in the repository at `transport/install-v1.json`. Its contents are independent of the owner and issuer. The standalone guide documents least-privilege local bearer grants for installations using a token-capable client. [Installation contract](../../transport/install-v1.json) · [Owner configuration](standalone.md)
