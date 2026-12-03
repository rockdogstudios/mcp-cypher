# Peer enrollment, rotation and owner recovery

Each installation has its own stable identity ID, Ed25519 signing key and HTTPS service endpoint. A private invitation establishes the initial association with a particular person. Owners compare the invitation and claimant details through their trusted social channel before approving. A self-signed certificate establishes control of the advertised key. Its subject name alone carries no identity authority.

## Wire operations

| Operation | Channel and input | Durable result |
|---|---|---|
| Offer | Owner privately shares a v1 `enrollment_offer`, including the token and issuer’s signed identity and client certificate. | Issuer stores the token digest and deadline. The invitation expires exactly 3600 seconds (one hour) after creation; previously issued 300-second signed offers retain their original earlier deadline. |
| Claim | Claimant consents locally, pins the issuer, and sends `enrollment_claim` to `POST /v1/claims` over server-authenticated HTTPS at the verified issuer. | Issuer verifies claimant proof and token, and records the full public claimant identity, certificate and claim digest in one transaction. The reply says `claimed`. An identical retry within the window is safe. |
| Approve and register | Issuer owner approves the specific claimant before expiry. Issuer sends the stored `register` relationship record to the claimant’s `POST /v1/registrations` using mutual TLS. | Claimant verifies the issuer against its pending contact, activates and returns the `registered` record. Claimant sends that record to the issuer’s registration route using its own mutual TLS identity. Issuer activates and acknowledges. Committed registration can be retried after the invitation expires. |
| Rotate | Owner durably stages a new private key and client certificate. For each active relationship, send its stored `key_rotation` notice to `POST /v1/rotations` over server-authenticated HTTPS at the pinned peer endpoint. | Receiver verifies both signatures, the recipient, active local relationship, same identity and endpoint, and exact consecutive version. One transaction replaces the peer key and certificate and records the accepted notice. An exact retry of the current transition returns the same version. |
| Deliver | `POST /v1/messages` at the peer endpoint using mutual TLS and the currently enrolled recipient-side pin. | Only an active relationship admits a one-recipient message. The local outbox is cleared after a matching acknowledgment. |

Routes are relative to the installation base path. The original transport fixture uses separate loopback listeners. The implementation gateway serves all operations on one verified installation base, checks the presented TLS client credential against the enrolled relationship on protected routes and authorizes owner requests separately. [Single-endpoint host profile](installation.md) The fixture accepts UTF-8 JSON up to 1 MiB. Duplicate JSON object names, unknown envelope fields and unsupported protocol versions are rejected. [Wire schema](wire.schema.json) · [Established-peer transport](peer-https.md)

## Proof fields and trust

The certificate field is unpadded base64url of the exact DER encoding of a currently valid, self-signed, non-CA Ed25519 leaf with client authentication usage. Its raw public key must match the identity. The compact JWS protected header has exactly two fields, `alg` set to `EdDSA` and `typ` set to the operation below. Validate the permitted algorithm, expected key, audience, issuer and exact claims. Reject duplicate JSON names in the protected header and payload. A digest is lowercase hexadecimal SHA-256. The certificate digest covers DER bytes and the token digest covers the UTF-8 token string. [JSON Web Signature](https://www.rfc-editor.org/rfc/rfc7515.html) · [Edwards-Curve Algorithms for JOSE](https://www.rfc-editor.org/rfc/rfc8037.html)

Every proof contains `iss` (identity ID), `aud`, the complete wire `identity`, `relationship_id` and `certificate_sha256`.

| Protected type | Audience | Additional claims |
|---|---|---|
| `cypher-offer-v1` | Issuer’s own ID, as the claimant is unknown | `created_at`, `expires_at`, `token_sha256` |
| `cypher-claim-v1` | Issuer of this invitation | `token_sha256` |
| `cypher-rotate-old-v1` and `cypher-rotate-new-v1` | Receiving contact’s identity ID | Both sign the same new identity and certificate digest, plus `previous_key` and `previous_version`. The current key signs the old proof and the replacement key signs the new proof. |

During a rotation the owner transaction advances the local version, revokes unclaimed invitations and persists the exact per-contact notices. Pending registrations must be completed or explicitly blocked by their owner before rotation. Retain notices for ordered replay across restarts. A receiver two versions behind applies each transition in order. The reference rejects a skipped version and rejects rollback after a later transition. Issuing or claiming an invitation from an owner process carrying a retired key also fails. A blocked relationship or different endpoint requires owner intervention. Refresh the host's client-certificate trust context when pins change. Each protected request still checks current SQLite state, including those on connections opened before rotation.

## Cold recovery

Quiesce writes and create a consistent SQLite snapshot using the SQLite backup API. The reference encrypts and authenticates the snapshot with a separate random Fernet key. Wrap the current Ed25519 private key as password-encrypted PKCS#8. Store the wrapped signing key, strong recovery secret, vault key and a trusted record of the **latest** ciphertext digest under owner-controlled custody. The digest provides rollback detection only while that trusted record stays current and independent of the snapshot. [Cryptography key serialization](https://cryptography.io/en/latest/hazmat/primitives/asymmetric/serialization/)

Fence the old writer before restoring. Verify the trusted digest, decrypt, check SQLite integrity and foreign keys, and match the expected installation identity, key version and current signing key. Publish only to a new local database path with owner-only permissions. Queue entries, private notes, peer pins and unsent rotation notices survive the restore. Restore the deployment’s TLS material and secret-store bindings before resuming its listeners. An owner who loses both current signing material and its verified backup must establish a new identity and invite contacts again.

The reference exercises recovery offline. The cross-implementation suite exercises both roles and resumes after recovery. Production still needs the owner’s actual vault and freshness custody, writer fencing, a renewal drill and scheduled retries. [Gateway and interoperability evidence](installation.md) [Enrollment and rotation](../../conformance/key_lifecycle.py) · [Recovery](../../conformance/recovery.py) · [SQLite migration](../../schema/key-lifecycle-v1.sql)
