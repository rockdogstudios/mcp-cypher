# Cypher — Request for Proposal (v1.3)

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

## Creative commission — fresh start

This revision supersedes all earlier creative directions, proposals and exploratory references. None is approved or required. Preserve the technical commission above; originate the creative direction independently. Submit one cohesive proposal (explicit owner exception to the default multiple-proposal requirement).

### Gate A — envision the world

First create Cypher's world. What do you see? Ground it in the Rock Dog Studios aesthetic: bold energy and attitude, precision, high-end fashion, contemporary Black American urban culture and sophisticated architectural sensibility. Focus on relationships among millennials who came of age in the hip-hop generation: familiarity, trust, friendship, banter and connection. Minimize music-industry nostalgia and cypherpunk motifs. Authenticity is not ordinariness; sophistication is not sterile luxury. Make the world enticing and culturally credible, with a distinctive visual grammar rather than unrelated documentary scenes or generic technology imagery.

Present three cohesive, production-intent editorial visual studies from the same world, showing emotional and visual progression and explaining what the world suggests about the eventual experience. No prior reference is mandatory. Do not design the interface or commit to casting yet. Stop for owner acceptance of the world.

### Gate B — independent celebrity ambassadors

Retain two original fictional adult DSD celebrity brand ambassadors as the eventual spokespersons, not proprietors, product employees, founders, operators or matchmakers:
- Man: single, mid-40s, sophisticated, at home in the neo-soul/spoken-word community.
- Woman: single, late twenties, retired DSD cover model whose primary occupation is independent OnlyFans content creation. This is backstory only, not adult promotion or a directive for sexual imagery.

Their independent lives, careers, tastes, social relationships and public identities must be believable without Cypher. They are friendly foes, with witty, light flirtation and entirely platonic chemistry; all brand appearances are all-ages. Everything else, including names, individual style and creative interpretation, is open. Explore five distinct potential pairs after world acceptance, using production-intent photographic studies rather than cartoon substitutes. Present individual biographies, HALO.md and DSD body architecture proposals, independently considered wardrobes and paired editorial studies that communicate their personalities and dynamic. Observe current DSD workflow, obtain explicit authorization before paid production or intake submission, and do not canonically register exploratory characters. The selected pair becomes the campaign talent after owner approval. Site uses approved delivery assets only, not direct DSD master access.

### Gate C — complete proposal

After owner accepts the pair, let the approved world and independent personalities guide a cohesive public website. Make agent-led installation and private correspondence tangible. Originate typography, materials, color, sound, motion and bespoke functional glyphs. Show complete public views and intentional transitions, including installation, protocol/help, privacy and direct arrivals. Keep the experience responsive, accessible, all-ages and visually consistent. Do not substitute generic layouts, rudimentary cartoon imagery or a styled landing page for an actual proposal. The ambassadors' lives do not revolve around Cypher; their appearances are editorial and occasional.

## Submission and decision

Follow current RDS Official Skills. One complete proposal includes a concise PDF, richer interactive HTML presentation on an isolated five-digit presentation port, brand-matched 60–90-second audio elevator pitch with transcript, decision book, traceability, commercial and running costs, security/data-ownership decisions, conformance plan and schema-validated ZIP. Verify the rendered experience on appropriate desktop and mobile viewports. Optional Sui/Nostr and alerts remain separately scoped. Each gate requires owner acceptance before proceeding; implementation, deployment and production spend require separate authorization. No inherited creative direction, casting selection or asset approval.
