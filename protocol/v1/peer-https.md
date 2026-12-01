# Established-peer HTTPS delivery · proposed v1 profile

This profile covers sending a message after reciprocal registration. It binds a sender to the Ed25519 identity key already pinned on the receiver’s relationship row. The owner agent can run the sender inside an existing installation. The recipient needs an HTTPS listener capable of authenticating client certificates. Standard TLS libraries perform the key agreement and proof of possession. This draft leaves the existing invitation, profile and message JSON formats intact.

## Connection and authority

1. Load the recipient’s HTTPS base endpoint from the local active relationship. Append `/v1/messages` to its base path after stripping any trailing slash. Enrolled base endpoints must have a host and omit user information, query and fragment. Use the configured HTTPS trust anchors and validate the server certificate against the enrolled hostname or IP address. Disable redirects. A changed endpoint requires authenticated re-enrollment or migration.
2. Use a full TLS 1.3 handshake with client authentication and ephemeral key agreement. The sender presents a valid client certificate carrying its installation’s Ed25519 public key and proves possession with the TLS handshake. This profile disables early data and session resumption, so each new connection supplies a fresh proof. One authenticated connection may carry multiple requests. Apply the current relationship status to every request.
3. The receiving installation obtains the client key from its own completed TLS connection. It verifies certificate validity and client usage against locally provisioned trust, extracts the 32 raw public-key bytes and compares their unpadded base64url representation to the current relationship pin. The relationship ID locates the row. The authenticated key, expected sender, local recipient and active relationship together authorize delivery. Client-supplied headers, certificate subject names and asserted sender IDs cannot grant access. A peer certificate conveys no owner or administrative rights.
4. The receiver authenticates the caller’s installation key. The caller authenticates the receiving service at the enrolled endpoint using TLS service identity. The acknowledgment travels on that authenticated response channel. The receiver’s HTTPS service key can be managed separately from its outbound peer identity key. Message content is available at the receiving installation and TLS termination point.

TLS 1.3 defines the handshake and certificate proof. Service identity verification binds the receiving endpoint to its reference identity. These are the standards used by the proposed profile. [TLS 1.3, RFC 9846](https://www.rfc-editor.org/rfc/rfc9846.html) · [Service Identity in TLS, RFC 9525](https://www.rfc-editor.org/rfc/rfc9525.html)

## Request, commit and retry

POST one v1 `message` as UTF-8 `application/json`. The sender uses the same logical message ID on retries. Receivers reject duplicate JSON keys, including in nested objects, and validate the closed wire schema. The conformance HTTP/1.1 fixture accepts a single Content-Length and caps the request at 1 MiB, sufficient for the maximum v1 body in a compact JSON envelope. Owner credentials, private notes and invitation tokens stay outside this operation.

| Outcome | Receiver behavior | Sender behavior |
|---|---|---|
| New authorized message | Commit the envelope to one relationship. Return HTTP 200 with its v1 acknowledgment. | Check the acknowledgment’s type, version, status, reversed participants, relationship and message ID before clearing the outbox entry. |
| Identical retry | Return HTTP 200 and the same acknowledgment, including after a lost response. | Complete the original outbox entry. |
| Same ID, different content on an authorized relationship | Return HTTP 409. Preserve the committed message. | Surface a conflict for reconciliation. |
| Missing or untrusted client certificate | Fail the dedicated peer handshake or deny the operation on the shared listener. | Retain the outstanding entry pending credential repair. |
| Unknown, blocked or mismatched relationship, sender key or recipient | Refuse delivery. Expose a generic HTTP 403 after a successful handshake. | Suspend automatic delivery to that contact pending reconciliation. |
| Malformed or unsupported body | Return HTTP 400, 413 for an oversized request or 415 for unsupported media. | Surface the error locally. |
| Interrupted exchange or transient receiver failure | Commit either the complete message or nothing. | Keep queued and retry the same logical record with backoff. |

Validate authorization again inside the SQLite write transaction. Receipt time and replay checks are local. A delayed offline message can legitimately have an old creation time. Owners may block a contact between TLS handshakes or between requests on an open connection.

## Conformance evidence and pilot dependencies

The local harness creates disposable owner identities and TLS credentials. A signed private invitation enrolls the two peer leaves and the owners complete reciprocal registration over mutually authenticated HTTPS. An independent Go delivery client checks the Python receiver’s acknowledgment. Other scenarios check duplicate delivery, a mismatched certificate, blocking and separation of owner operations. The recovery scenario restores an outstanding rotation and queued message, retries the notice, delivers with the replacement credential and confirms the old key is denied.

The Go gateway now serves a single-endpoint profile and checks the enrolled leaf for each peer request. The integrated suite also exchanges enrollment, registration, profile and rotation records between independent implementations. A public pilot still needs host-specific routing and credential renewal verification, abuse controls and durable retry scheduling. [Host profile and integration scenarios](installation.md)

[Enrollment, rotation and recovery](key-lifecycle.md) · [Receiver adapter](../../conformance/peer_https.py) · [Go delivery client](../../conformance/https_client.go) · [HTTPS scenarios](../../conformance/test_peer_https.py)
