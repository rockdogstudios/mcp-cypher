# Embedded owner authentication — isolated candidate review

**2026-12-02 · candidate `0.1.0-rc.3.auth.1` · functional synthetic acceptance PASS; production and private client acceptance HOLD.**

Base: exact published RC.2 source `9fc9f2d01cb2fa2c7fd46b1448a2e1a050de08df`. The owner-authorized component handoff selected Authelia's OAuth library, not its daemon, go-webauthn and SQLite. This candidate implements that selection as an opt-in authority inside the existing Go gateway, with no additional service, external provider, wallet, chain or subscription. The peer identity/key protocol, correspondence database/schema, Python runtime, public website, RC.2 release archive and QR/Black Book scope are unchanged. The small native browser consent and credential-management pages are part of the issuer only, not approval to implement the private correspondence client.

## Component lock and boundary

| Component | Exact pinned version | Role |
| --- | --- | --- |
| `authelia.com/provider/oauth2` | v0.4.6 | Authorization code + S256 PKCE, rotating refresh, stateful introspection, revocation, OAuth 2.1 profile and RFC 8414 metadata |
| `github.com/go-webauthn/webauthn` | v0.18.2 | Native WebAuthn registration and assertions with user verification required |
| `modernc.org/sqlite` | v1.62.0 | Private, Go-owned auth SQLite file beside the existing owner state; pure Go |
| `github.com/modelcontextprotocol/go-sdk` | v1.8.0 | Existing MCP transport/tool surface, retained |

The lock includes exact module checksums (including selected direct versions from the component handoff) and transitive versions. The auth database stores provider-generated token signatures and sanitized request/session data, approved public clients, WebAuthn public credential records, owner binding, short-lived browser ceremonies and audit events. Provider transaction hooks and the sole-writer fence are enforced. There is no exposed introspection client secret or introspection endpoint in embedded mode: the gateway calls the provider's stateful introspection API directly. External OAuth introspection and the original local-bearer mode remain available as separate choices. Metadata does not advertise public dynamic registration, CIMD, OIDC, implicit or password grant.

## Exact artifact and local evidence

Linux/amd64 candidate archive SHA-256: `63955d8689d3fa6d3f6a346677387c0dddcc347a13df1441b8989e3f53923c52` (18,030,775 bytes). Built with `scripts/build-correspondence`, Go 1.27.4, CGO disabled and locked local modules. The inventory/third-party license generation passed. No version tag or public release is issued by this review.

| Gate | Observed outcome |
| --- | --- |
| Native passkey | Real Chrome 156.0.8078.4 and Playwright 1.65.1 (Bun 1.4.5) with disposable CDP virtual authenticators: protected first enrollment, native assertion, explicit consent (client, scope, resource, callback), independent virtual credential enrollment, assertion with replacement and old-credential retirement. |
| Standards client | Official MCP TypeScript SDK **1.29.0** discovered RFC 9728/8414 metadata, completed browser-mediated S256 authorization code exchange with a real loopback callback and called the identity tool. A separate explicitly scoped agent received identity-only tool discovery and correctly lacked contact permissions. SDK clients that request all advertised scopes need explicit scope selection for narrower registrations. |
| Rotation and revocation | Access and refresh persisted across gateway restart; standard renewal rotated both, retired old access, and retained unrelated grant. Owner grant revoke preserved other client; provider test also verified RFC 7009 revocation, stale-refresh-family retirement, access expiry, refresh-token exclusion from bearer access and storage unavailability. |
| Recovery and continuity | Missing embedded credential made owner access return 503 while the established independent Go peer still delivered. The existing encrypted correspondence checkpoint was restored without auth state; the local administrator reset all owner credentials/grants and replaced the separate OAuth key. Before owner reenrollment, peer delivery still worked. Fresh passkey and grant restored exactly the existing identity, contact list, private note, queued message ID and inbox; original queue and a new message delivered after recovery. Old owner tokens remained retired. |
| Original compatibility | Existing isolated readiness suite: **21 passed, one skipped** (the native-browser journey ran and passed separately; totals 22 unique Python cases). Included original pinned official TypeScript SDK 1.27.1 external-issuer and bearer-capable scenarios, reciprocal v1 enrollment with independent Go peer in each role, key rotation, encrypted restore, idempotent delivery, receipt and credential checks. Original local bearer tests and strict peer query/routing checks passed. |
| Go checks | 8 named tests passed across transport/owner packages; `go vet ./...` and `go mod verify` passed. |

All identities, authenticators, secrets, TLS certificates, clients and peer state were freshly generated synthetic fixtures. Both networked checks ran in separate offline Bubblewrap namespaces with ephemeral loopback listeners, a disposable machine identity and no production directories or credentials mounted. The virtual authenticator verifies browser-mediated WebAuthn, not actual physical hardware or production TLS. Chromium ignored only the isolated synthetic certificate; the independent SDK and test HTTP clients used the fixture certificate as their trust root.

## Measured integrated footprint

Same Linux/amd64 host, Go 1.27.4, `GOMAXPROCS=2` for integrated runtime. The baseline stripped executable was rebuilt from the pinned RC.2 source using the same `-trimpath -buildvcs=false -ldflags='-s -w'` as the candidate stripped executable. Published RC.2 and exact candidate packages use the existing unstripped package builder. The runtime sample used the rebuilt RC.2 gateway with the existing backend and peer, then the actual unstripped packaged candidate with equivalent synthetic state. RSS is gateway process only; existing Python backend resources are not included. Samples every 30 ms are indicative, not a load or maximum-memory guarantee.

| Metric | RC.2 | Embedded candidate |
| --- | ---: | ---: |
| Stripped integrated gateway executable | 9.37 MiB (9,822,368 B) | 21.89 MiB (22,950,048 B) |
| gzip of stripped executable | 3.72 MiB (3,902,631 B) | 8.86 MiB (9,290,380 B) |
| Packaged unstripped gateway | 13.72 MiB | 31.94 MiB |
| Full compressed installation archive | 7.35 MiB | 17.20 MiB |
| Gateway RSS sampled before migration / idle after startup | 14.24 MiB (14,584 KiB) | 19.05 MiB (19,504 KiB) |
| Gateway RSS after native enrollment, restore and owner calls | Not sampled at matching load | 24.87 MiB (25,468 KiB) |
| Sampled peak during lifecycle | Not sampled | 26.01 MiB (26,636 KiB) |
| Candidate starting process to first owner response | — | 72 ms (readiness polling included) |
| Private auth directory after two grants / after recovery | — | 72 KiB / 72 KiB (73,728 B each) |

The same-flag stripped growth is **12.52 MiB**, not the component fixture size added to the RC.2 executable. The measured candidate keeps the existing two-process topology; no additional issuer daemon or database server was running. Retain the component handoff's conservative planning allowance until representative workload and operational resource limits are measured.

## Reproduce and continue

See [standalone owner authority configuration](standalone.md#embedded-owner-authority-opt-in-review-candidate). Build the exact locked module tree with Go 1.27.4 and the existing package builder. Run the original `scripts/check-readiness <candidate-archive>` with the compiled pinned `conformance/sdk-client/review.ts` fixture supplied via `CYPHER_SDK_TEST_CLIENT`; the browser test deliberately runs separately. Run `scripts/check-owner-auth <candidate-archive> <bun> <playwright-node-modules-dir> <chromium-executable> <rc2-gateway> <sdk-node-modules-dir>` with the stated local SDK package versions. The script mounts only disposable test inputs and local toolchains into the namespace and prints nonsecret footprint metrics.

**Remaining gate, not production permission:** fresh independent code/security review and physical authenticators (including supported real owner devices and actual client scope-selection behavior), upstream patched-version/advisory and complete distribution-license/SBOM review, verified host-specific private-volume/systemd credential configuration and request/resource limits, and operational recovery rehearsal with the actual authorized owner. No automated restoration of stale auth databases is supported; restore correspondence under existing checkpoint custody and deliberately reset/rekey owner auth before reopening the listener. Existing QR invitation privacy/scan and Black Book functional acceptance remain separate and required before their client work; this candidate does not expand any owner tool or peer capability.

No production process, DNS, ingress, provider, existing owner database, real invitation, external communications or spending was changed or used.
