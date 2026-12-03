# cypher.contact

Cypher is a personal messaging protocol and manager. The static site hosts no account, directory or inbox. The example QR contains no active invitation.

## Build

```sh
bun install --frozen-lockfile
bun run build
bun test
bun run test:browser
```

The build verifies the release and media digests, prerenders five pages and stages the installation contract, archive, checksum and guides. Serve only `dist/`.

- Pages: `/`, `/install/`, `/protocol/`, `/privacy/`, `/terms/`.
- Discovery: `/llms.txt`, `/robots.txt`, `/sitemap.xml`, `/install/v1.json`, `/releases/release.json`.
- Guides: `/install/README.md`, `/install/RECOVERY.md`.
