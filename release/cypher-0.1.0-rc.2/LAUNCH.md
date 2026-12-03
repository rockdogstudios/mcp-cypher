# RC.2 standalone launch verification — 2 December 2026

The owner approved launch independently of the public website and editorial production. Publish the exact reviewed pre-release; do not relabel or rebuild it as a stable release.

| Item | Evidence |
|---|---|
| Remote source revision | `9fc9f2d01cb2fa2c7fd46b1448a2e1a050de08df` |
| Published tag | [`v0.1.0-rc.2`](https://github.com/rockdogstudios/mcp-cypher/tree/v0.1.0-rc.2) (remote peeled commit matches source) |
| Exact archive SHA-256 | `c75a3ab75218669cd2217b67909c1a0be47427e6d8a1da6cd2f9db50d39fb168` |
| Gateway SHA-256 inside archive | `9a605ee1f5a24f9ddea706a220d2c62d8d2e5fd2be6f20bf49563b7bbc689137` |
| Suite | `CYPHER_SDK_TEST_CLIENT=<compiled official SDK fixture> ./scripts/check-readiness release/cypher-0.1.0-rc.2/cypher-0.1.0-rc.2-linux-amd64.tar.gz` |
| Result | 21/21 isolated Python tests, including independent Go peer and official TypeScript SDK/PKCE; all 3 Go transport tests passed. Exact archive digest logged at start. |

The package is Linux/amd64 with local SQLite, service-private credentials and Go TLS gateway. The public installation contract does not provide an owner's token or authorize deployment. [Install component](../../protocol/v1/standalone.md) · [Contract v1](../../transport/install-v1.json) · [Exact archive digest](SHA256SUMS) · [Recovery](../../protocol/v1/RECOVERY.md).

The public source and archive are available regardless of the public site. This is a **controlled pre-release**, not a claim that any particular owner's production endpoint is live. Live routing, host credentials, owner consent and recovery gates apply on each installation. The personal deployment is tracked in its own repository; publishing this component does not change any owner service or data.
