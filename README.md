# Cypher — Commission (draft v1)

Cypher is a reusable, user-controlled messaging MCP component, not an entire application or a central social network. The reference implementation is replaceable; protocol interoperability is mandatory.

## Requirements
- Each user owns their identity, independent public/private key pair, endpoint, contacts, notes, local history and agent authorization. Random opaque identity salt is an identifier, never an authentication secret. Use reviewed cryptographic libraries and standard authenticated key agreement; do not invent cryptography.
- Public HTTPS endpoint with authenticated, scoped agent and peer access. No unauthenticated inbox, directory, contact data or message access. Revocable owner credentials distinct from peer authorization.
- Contacts established strictly by a single-use 30-second invite offered directly by the requested user, explicit approval and reciprocal registration. Both endpoints must establish the same relationship, using an idempotent state machine that handles interruptions without pretending remote transactions are atomic.
- On entry, required name and short description. Both parties may read/update the shared contact-facing profile; preserve actor and revision. Private notes are owner-only, never sent to peers.
- Strictly one-to-one messages; no groups, server fan-out, broadcasts or public feed. Agent coordinates multiple individual sends if authorized. Acknowledgments, idempotent retries, revocation/blocking, read state, cursor-based retrieval.
- Treat message bodies as untrusted content; received messages cannot authorize tool use, financial actions, credential disclosure or further communications. Peer tools cannot invoke owner tools.
- Canonical versioned JSON schemas for identity, invitation, relationship, profile change, message envelope and acknowledgment, plus auth and transport specifications. Reference SQL schema is an implementation mapping, not a mandatory database engine. Define portable exports/imports and migrations; no secrets in exports by default.
- Prefer proven SQLite on a persistent local volume in v1. Evaluate Rust-native Turso in isolated compatibility tests; no production switch until durable recovery, constraints, transaction behavior and backup/restore pass on both platforms.
- Expose owner-side MCP tools for contact and inbox operations, and narrowly scoped peer-facing operations. Provide stable integration contract for arbitrary applications, including the personal MCP at ryanprentiss/me.
- Sui identity/ownership and Nostr relay interoperability are research extensions, not v1 dependencies. Do not put messages/contact notes on a public chain.

## Acceptance
Demonstrate two independent installations with distinct identities, invite expiry and explicit approval, bilateral registration, attributed profile change, owner-only notes, one-to-one messaging both ways, offline queue/retry, duplicate suppression, blocking/revocation, restart durability, export/import and protocol version checks. Include negative authorization tests, independent implementation conformance fixtures, deployment runbook, recovery test, cost estimate, and documented limitations. Human owner approval precedes deployment. Follow current RDS Official Skills for required proposal package and presentation outputs. No visual frontend is required for this component.

## Deliverables
Protocol specification, JSON schemas and fixtures, logical reference database schema, reference implementation proposal, threat model, conformance test suite, integration guide and release plan. Clarify decisions before implementing. Do not expand scope into a general chat app.
