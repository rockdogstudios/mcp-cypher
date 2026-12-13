# Cypher 0.1.0-beta.5

Linux amd64 reference implementation. Hardens owner browser session isolation and CSRF enforcement, documents reproducible SQLCipher build and readiness checks with fail-clear prerequisites, propagates outbound peer request context, expands IPv6 non-public egress filters, fixes offline migration/restore ordering and rotation runbook guidance, and updates `cypher.contact` with a favicon and clearer self-hosting copy.

- [Implementation archive](cypher-0.1.0-beta.5-linux-amd64.tar.gz) · [SHA-256](SHA256SUMS) · [Release manifest](release.json)
- [Installation contract](../../transport/install-v1.json) · [Get started](../../protocol/v1/standalone.md) · [Owner event subscriptions](../../protocol/v1/black-book.md#owner-event-subscriptions) · [Recovery](../../protocol/v1/RECOVERY.md) · [Reproducible build & readiness](../../scripts/README.md)
- [Source](https://github.com/rockdogstudios/mcp-cypher/tree/d20a00d205311c73a96863175636cce07bcb9982)

Two-service Layer-4 TLS 1.3 and Ed25519 mTLS messaging passed over disposable Railway TCP proxies using a private test CA in a single region; independent cross-server messaging verification with public CA trust and separate operators remains pending. Use only on a compatible owner-authorized host with genuine device verification and explicit scope consent. Dependency notices are included in the archive. No project-wide open-source license has been declared.
