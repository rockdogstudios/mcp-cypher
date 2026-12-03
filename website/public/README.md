# cypher.contact · public beta

The Record Room is the owner-approved opening world. This static site introduces Cypher, the personal messaging protocol and manager, without hosting an account, directory or inbox. The private agent invitation example is illustrative; its QR contains no active invitation or endpoint.

## Build

```sh
cd website/public
bun install --frozen-lockfile
bun run build
bun test
bun run test:browser
```

The exact native.6 source pin, archive SHA-256 and installation contract SHA-256 live in `src/release.ts`. Build verifies the pinned release and image derivatives, prerenders all five semantic pages, stages the exact contract and archive, generates the release manifest/checksum and stages the public installation and recovery guides. The web guide omits the build/review-only section; the bundled artifact remains unchanged. Serve **only `dist/`**. No repository root, private data, originals, test evidence, or logs.

- Public routes `/`, `/install/`, `/protocol/`, `/privacy/`, `/terms/`.
- Discovery `/llms.txt`, `/robots.txt`, `/sitemap.xml`, `/install/v1.json`, `/releases/release.json`.
- Immutable native.6 archive and checksum, `/install/README.md`, `/install/RECOVERY.md`.

All five routes must be readable without JavaScript. Verify actual artifact hashes, desktop/mobile/320px and no-JS discovery, clipboard, the example QR, and the explicit beta/interoperability and licensing disclosures. The original PNG is retained outside the public Git tree; use `CYPHER_REQUIRE_MASTER=1` with an owner-local copy for its exact hash check. Public HTTPS rollout requires exact-host configuration, verified artifact and DNS readback, and preserved unrelated services. No MCP registry or media production.
