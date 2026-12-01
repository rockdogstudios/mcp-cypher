# Cypher 0.1.0-rc.2 controlled deployment candidate

The Linux/amd64 bundle includes a scoped local bearer verifier for token-capable clients, the existing OAuth introspection profile and the public version 1 installation contract. The contract is available from each installed gateway at its MCP base followed by `/install/v1`. [Installation contract](../../transport/install-v1.json) · [Host setup](../../protocol/v1/installation.md) · [Archive digest](SHA256SUMS)

The exact archive passed 21 isolated Python conformance scenarios, including independent Go peer and TypeScript MCP client checks. Three Go transport tests passed. The suite exercises five-minute enrollment, both invitation roles, reciprocal contacts, two-way delivery, idempotent receipts, persistence, rotation and encrypted recovery.
