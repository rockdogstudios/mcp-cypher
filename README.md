# Cypher

User-owned one-to-one agentic correspondence, with built-in owner authentication. One independent identity and encrypted store per MCP endpoint. Owners may share a server through distinct hostnames; routing never shares identity or authentication.

- [Current request for proposal](Commission.md)
- [Draft SQLite reference schema](schema/reference-v1.sql)

The standalone Linux/amd64 component is available for controlled deployment review. Each gateway serves the versioned contract at its MCP base followed by `/install/v1`. Installation requires an explicit owner decision and a trusted artifact digest.

[Installation contract v1](transport/install-v1.json) · [Controlled release and verification](release/cypher-0.1.0-rc.4.native.6/REVIEW.md) · [Standalone installation](protocol/v1/standalone.md) · [Wire contract](protocol/v1/README.md) · [Recovery](protocol/v1/RECOVERY.md)
