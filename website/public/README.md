# cypher.contact · Opening edition

Static, local-data-free protocol website. It does not host user correspondence, store contacts, register people or authenticate agents. It introduces Cypher as a personal messaging protocol and manager. Connection guidance leads to the immutable implementation archive, documentation and versioned installation contract. The owner selected **The Record Room**, the exact approved 1536×1024 PNG, as the first empty opening-time café master. The owner-review composition is a cinematic entrance: the room itself occupies the desktop viewport, with transparent edge navigation and a quiet underlined connection invitation in the shadowed aisle. The phone presents the complete full-width 3:2 scene, softly transitioning into the invitation. The natural conversation passage includes an [illustrative connection study](CONNECTION-STUDY.md): a genuine scannable, non-live QR example and two recognizable phone moments from a personal agent, rather than a feature grid. The `/install/` discovery route is a readable, unboxed “Get started with Cypher” continuation. The homepage uses only verified responsive full-source WebP derivatives; a centered desktop viewport crop and localized UI shading do not alter the file. No cast or other production is authorized. The earlier $36 media allowance remains declined and external media spend is $0. See [location and delivery record](../editorial/opening-time/README.md).

## Build and review

From the repository root:

```sh
cd website/public
bun install --frozen-lockfile
bun run build
bun test
bun run test:browser
```

The build compiles the same five Ripple page roots for browser hydration and build-time prerender, then writes full semantic HTML into the five static route files. The `.prerender/` intermediate is not served. The browser hydrates the existing DOM; no additional runtime server or provider is required. JavaScript-disabled visitors receive the complete content, image and links; only clipboard buttons are hidden and the instructions/checksum remain selectable.

The browser test uses Playwright Chromium (install its matching browser using `bunx playwright install chromium` if needed; `CYPHER_BROWSER_EXECUTABLE` can select an installed compatible Chromium). It starts only a disposable loopback server on an OS-assigned port, stops it on exit, and emits [rendered review evidence](evidence/browser-check.json). The build checks public derivative SHA-256/dimensions/byte budgets and the approved source pin, checks the archive SHA-256, and mirrors the exact versioned installation contract from `transport/install-v1.json` into `dist/install/v1.json`. The contract is not generated from site copy. For owner-local original verification, run `CYPHER_REQUIRE_MASTER=1 bun run build` and `CYPHER_REQUIRE_MASTER=1 bun test`. The exact PNG is retained locally outside the public Git branch and served root.

Public host serves **only `dist/`**, never repository root, correspondence archives/state, private staging, location masters, or website-production sources. Deploy as static files with directory index handling, JSON content type for `/install/v1.json`, and HTTPS for the exact host. Direct entry/reload must work at `/`, `/install/`, `/protocol/`, `/privacy/`, `/terms/`; `/install/v1.json` must return the exact bytes. `robots.txt`, sitemap and canonical links remain included. `/llms.txt` is a concise plain-text discovery document with canonical product/install/protocol/privacy/terms links and the immutable contract, package and checksum; every page advertises it as an alternate resource. Serve it as `text/plain`. Serve `/media/record-room-{600,900,1536}.webp` with `image/webp`; do not serve the original PNG or editorial archive. Content has no runtime external dependency; implementation archive and guides point at the immutable GitHub source commit. Site outage cannot interrupt installed correspondence.

## Rollout boundary

The review build awaits explicit owner art-direction and [draft terms/licensing review](TERMS-REVIEW.md) before any public deployment. No project-wide open-source license is verified, and none was selected or added. The observed `https://cypher.contact/` TLS handshake did not complete on 2 December. No live hosting/DNS configuration was changed. For publication, use a dedicated static site deployment, verify preview artifact and five routes plus install JSON before pointing only the product domain; verify public TLS and compare contract digest after cutover. Preserve previous DNS and rollback to prior static release/staging endpoint as applicable. Do not touch the personal host or any shared ingress for this website.

## Evidence

- [Public copy audit](COPY-AUDIT.md) · [Rendered copy inventory](evidence/public-copy-check.json)
- [Agent discovery and no-JavaScript parity](evidence/agent-discovery-check.json) · [No-JS opening](evidence/no-js-home-390.png) · [No-JS install](evidence/no-js-install-390.png)

- [Connection study desktop](evidence/connection-1440.png) · [phone](evidence/connection-390.png) · [no-JS](evidence/connection-no-js-390.png) · [actual QR decode](evidence/qr-decode-check.json)
- [Desktop opening](evidence/home-1440.png) · [Phone opening](evidence/home-390.png)
- [Desktop first viewport](evidence/opening-viewport-1440.png) · [Phone first viewport](evidence/opening-viewport-390.png)
- [Desktop direct installation](evidence/install-1440.png) · [Phone direct installation](evidence/install-390.png)
- [Desktop install arrival](evidence/install-viewport-1440.png) · [Phone install arrival](evidence/install-viewport-390.png)
- [Protocol](evidence/protocol-1440.png) · [Privacy](evidence/privacy-390.png) · [Terms](evidence/terms-390.png) · [Master/derivative verification](evidence/media-check.json)
- [World and visual rationale](../editorial/opening-time/DESIGN.md)
- Actual 1440×900 and 390×844 at DPR 2: image decode, responsive selection, full-bleed desktop 16:10 cover and 3:2 phone, edge-aligned image with no border, transparent absolute navigation, unboxed install link and photo in first viewport; fresh direct install arrival, all five routes, clipboard, first keyboard focus, no overflow, page errors or external requests, exact JSON and media bytes. [Browser evidence](evidence/browser-check.json).
- Hydration-enabled build JS ≈56 KB (gzip ≈21 KB); CSS ≈12 KB (gzip ≈4 KB). All five route documents are fully prerendered. The full-frame Record Room image has 45,718 / 86,026 / 215,218 byte derivatives; no paid media charges, fonts, trackers or runtime media connectors.

The exact supplied master is approved for this site, not registered in DSD Operator. Preserve its original bytes outside the served root and public Git, and publish only verified WebP copies after the owner reviews the visual composition. Supporting views and future people remain separate authorization gates; no new purchases/generation or ambassador submission is authorized. Do not embed DSD Operator or Brindle credentials, administrative URLs or private resource references.
