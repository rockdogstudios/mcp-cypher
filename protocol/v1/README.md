# Cypher v1 correspondence contract

Two owners each keep an installation, key pair, HTTPS endpoint and persistent SQLite database. The service runs on the owner’s host and communicates directly with enrolled peers. Other implementations can use a different database. The wire contract is UTF-8 JSON. Stored SQLite rows are local implementation details.

The schema defines identity, invitation, enrollment offer and claim, relationship registration, key rotation, attributed profile change, message and acknowledgment. Validate the version and closed field set before dispatch. Unknown versions and fields fail closed. Times are integer UTC Unix seconds. IDs are opaque, case-sensitive strings. Transport adapters must reject duplicate JSON keys before validation. The public key field holds a raw 32-byte Ed25519 verification key encoded as unpadded base64url. The identity ID is generated independently of the key. Each owner supplies a nonblank name and short description. A production identity adapter must persist the private key separately and validate endpoint and key encodings on enrollment.

[Host routing, owner authentication and interoperability](installation.md) · [Enrollment, rotation and recovery](key-lifecycle.md) · [Established-peer HTTPS delivery](peer-https.md) · [Wire schema](wire.schema.json) · [Examples](examples.json) · [SQLite mapping](../../schema/reference-v1.sql)

## Invitation and registration

1. The requested owner issues a random invitation ID and a 256-bit random token. Store only the token digest locally. Share the invitation directly and privately. Treat the token as confidential. The issuer’s clock is authoritative. Claim and first owner acceptance must both occur at or after creation and strictly before creation + 3600 seconds. New invitations have a fixed one-hour lifetime; previously issued 300-second signed invitations may be accepted only until their original deadline. Never extend an existing invitation.
2. The claimant owner consents to that issuer and persists a pending contact before sending a claim. The receiving transport must verify possession of the claimant’s key and bind the identity and endpoint. One transaction binds the first claimant to the invitation. Only an identical claim from that same identity may retry. Pending contacts cannot exchange messages.
3. The issuer owner approves the specific claimant. Persist acceptance and the original registration payload atomically. The shared relationship ID equals the original invitation ID. At revision 1 the shared name and description belong to this connection. The issuer can retry delivery of an already committed acceptance after expiry.
4. On authenticated registration from the pinned issuer, the claimant checks its own pending request and durably activates its local row. It returns the same record with phase `registered`. On that authenticated acknowledgment, the issuer activates its row. During interruption the claimant can be active while the issuer is pending. An early message stays queued for retry. Replayed registration cannot reopen a blocked contact or roll back a later profile edit.

## Profiles, private notes and messages

The issuer serializes shared-profile changes for this relationship. Either owner may propose an update with a unique event ID, claimed actor and base revision. The issuer binds the actor to the authenticated caller, commits revision + 1, then sends the accepted event to the claimant. The claimant accepts confirmations only from the issuer. Persist the event ID, actor, new revision and content together. Exact replays are idempotent. A stale revision or differing payload at the same ID is a conflict. Retrieve and reconcile missing revisions before retrying. Revoking or blocking a contact overrides every registration and delivery retry.

Private notes are owner-local. Keep them outside every peer serializer and peer tool. Owner tools and peer operations require distinct authorization. An inbound body is data. Storing or acknowledging it has no authority to execute a tool, disclose information or send another message.

Commit one outbound envelope with exactly one recipient and its outbox row in the same transaction. Bind each incoming envelope to the authenticated identity, pinned relationship, local recipient and active status. Commit before acknowledging. The acknowledgment reverses sender and recipient and identifies the original relationship and message. A retry of the same logical record returns the same receipt. Different content at that ID conflicts. Blocking cancels queued work and prevents new deliveries locally. Peers reconcile interruptions independently.

## Current limitations

Independent cross-server messaging verification is pending. Durable automatic retry scheduling, remote revocation propagation and general-purpose interoperable data export are not provided.
