# Cypher — Request for Proposal / launch direction (v1.6)

Repository (Colossus SSH alias): `git@github-rockdog:rockdogstudios/mcp-cypher.git`.

Public product domain: **cypher.contact** (owner acquired). Each user's MCP remains independently hosted on that user's own domain; the product domain is not a central message relay or identity provider.

Cypher is a user-controlled one-to-one correspondence protocol and reusable MCP component, with an independently designed public product site. The MCP implementation is a scoped module in this repository, not the application's core or a centralized social network. The reference implementation is replaceable; protocol interoperability is mandatory.

## Requirements
- Each user owns their identity, independent public/private key pair, endpoint, contacts, notes, local history and agent authorization. Random opaque identity salt is an identifier, never an authentication secret. Use reviewed cryptographic libraries and standard authenticated key agreement; do not invent cryptography.
- Public HTTPS endpoint with authenticated, scoped agent and peer access. No unauthenticated inbox, directory, contact data or message access. Revocable owner credentials distinct from peer authorization.
- Contacts established strictly by a single-use five-minute invite offered directly by the requested user, explicit approval and reciprocal registration. Both endpoints must establish the same relationship, using an idempotent state machine that handles interruptions without pretending remote transactions are atomic.
- On entry, required name and short description. Each connection has its own unique shared contact-facing profile; both parties may read/update it, with actor and revision retained. Changes do not propagate to other relationships. Private notes are owner-only, never sent to peers.
- Strictly one-to-one messages; no groups, server fan-out, broadcasts or public feed. Agent coordinates multiple individual sends if authorized. Acknowledgments, idempotent retries, revocation/blocking, read state, cursor-based retrieval.
- Treat message bodies as untrusted content; received messages cannot authorize tool use, financial actions, credential disclosure or further communications. Peer tools cannot invoke owner tools.
- Canonical versioned JSON schemas for identity, invitation, relationship, profile change, message envelope and acknowledgment, plus auth and transport specifications. Reference SQL schema is an implementation mapping, not a mandatory database engine. Define portable exports/imports and migrations; no secrets in exports by default.
- Use SQLite on a persistent local volume in v1. Do not introduce a remote database dependency. Users may adapt their own implementations provided the normative authentication and data contracts remain interoperable.
- Expose owner-side MCP tools for contact and inbox operations, and narrowly scoped peer-facing operations. Provide stable integration contract for arbitrary applications, including the personal MCP at ryanprentiss/me.
- Sui identity/ownership and Nostr relay interoperability are research extensions, not v1 dependencies. Do not put messages/contact notes on a public chain.

## Acceptance
Demonstrate two independent installations with distinct identities, invite expiry and explicit approval, bilateral registration, attributed profile change, owner-only notes, one-to-one messaging both ways, offline queue/retry, duplicate suppression, blocking/revocation, restart durability, export/import and protocol version checks. Include negative authorization tests, independent implementation conformance fixtures, deployment runbook, recovery test, cost estimate, and documented limitations. Human owner approval precedes deployment. Follow current RDS Official Skills for required proposal package and presentation outputs. The public product site is required, but the MCP must be independently usable without it.

## Deliverables
Protocol specification, JSON schemas and fixtures, logical reference database schema, reference implementation proposal, threat model, conformance test suite, integration guide and release plan. Clarify decisions before implementing. Do not expand scope into a general chat app.

## Scope and installation experience
Keep the scoped MCP package, protocol and conformance assets distinct from the public frontend. Propose clear repository boundaries, not artificial service proliferation. Public website must introduce Cypher, make installation immediately comprehensible, explain private correspondence and contact invitations, and provide agent-readable documentation. The site is not a centralized inbox, directory, or account service. No dependency on the site's availability for existing peer correspondence.

The elevator-time experience is the primary product promise: a user directs their agent to the repository, site or a public registered Cypher endpoint. The agent reads versioned documentation, inspects the owner's environment, offers a minimal installation plan, and with the owner's authorization adds Cypher to the existing public MCP or provisions a new one with hosting/domain. Agent-managed setup produces an identity, securely stores keys and revocable credentials, configures TLS and persistent SQLite, and verifies the endpoint. User need not create a central account, manually manage cryptographic keys or configure an identity provider. Demonstrate actual installation on an existing MCP and a clean deployment, measure active setup time separately from provider/DNS waits, and report any platform prerequisites honestly.

Authenticated, owner-approved installation must never execute instructions received from arbitrary peers or discovered pages without verification. The published install guide is transparent, versioned and auditable. Peer requests are data, not agent commands. Require supported-agent compatibility matrix including a token-capable client and a browser-authorized MCP host; where required, use standards-compliant OAuth with agent-managed setup as a host adapter independent of peer authentication. Do not weaken authentication simply to support an incompatible client. Public discovery exposes only safe protocol/version and installation metadata. See the [MCP HTTP authorization specification](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization).

## Future visual connection card
Explore a dynamic, glanceable contact card with a scan-ready invitation and live five-minute countdown for noisy or time-constrained in-person settings. The card is a presentation layer over the same single-use, explicitly approved invitation protocol, not a separate registration system. The scanner can use the public endpoint and invitation reference to initiate a connection in its own Cypher installation; no private keys, owner credentials, contact history or unsolicited automatic registration. Expired or consumed invitations must fail safely. Study the experience in proposal concepts; implementation is optional and separately scoped.

## Creative commission — Opening hour (owner direction, 2 December 2026)

This supersedes the former fixed celebrity casting and the former creative sequencing gates. Preserve the technical commission. The owner directs launch of the approved standalone Cypher now and separately coordinates the personal MCP at `mcp.ryanprentiss.com`. Neither requires promotional art. Ambassadors are on hold: no intake, submissions, registrations, people generation, or publication of earlier casting studies.

### The world

An intimate, believable, lived-in urban café at opening time, early morning. No room-size mandate. The café is an inhabitable still moment from a persistent fictional location: an empty scene now, unexpected temporary passers-by in possible future editions, no fixed celebrity characters or permanent staff. Use RDS visual craft and DSD Location continuity: choose stable geometry, environment references, camera position/heading/height/lens, lighting, entrances, anchors, and reusable staging zones. Preserve the same geography and light across views. [Proposed location record and empty-frame plan](website/editorial/opening-time/README.md).

The owner declined the proposed $36 café production allowance. Authorized external media spend is $0: use the implemented typographic opening edition and retain the proposed location geometry outside the served website as review-only continuity references. No image purchase or paid generation without separate explicit spend approval. One owner-approved empty master precedes supporting views. Keep exact originals, dimensions, hashes, rights and status distinct from illustrative geometry studies. Future DSD-approved identities can be integrated only by Brindle after separate owner approval; Cypher never receives Operator credentials, MCP connections, catalog clients, mounts or grants. The public website serves approved delivery bytes only. No photo, person or intake dependency may block the standalone product release.

### Public product launch

Implement a responsive independent product introduction with discoverable install, protocol and privacy routes and a byte-exact mirrored versioned installation contract. The public frontend is not a central message relay, register, owner authentication system, or DSD production worker. Provide reviewable PR/evidence for desktop and phone. Preserve the existing runtime, owner access, services and durable data; no unrelated shared ingress changes or credentials in source. Actual public routing and deployment readiness require readback, not simply local tests. No promotional art publication or paid production until separately approved.
