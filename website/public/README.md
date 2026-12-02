# cypher.contact · Opening edition

Static, local-data-free product website. It does not host user correspondence, store contacts, register people or authenticate agents. It introduces the standalone release and leads to its immutable archive, documentation and versioned installation contract. The opening-time café is editorial only; no photography or cast is approved for publication. The owner declined the $36 image allowance: the implemented typographic opening edition is the no-cost media launch option. No image purchase, license, paid generation, or promotional master is required for release. See [location proposal](../editorial/opening-time/README.md).

## Build and review

From the repository root:

```sh
cd website/public
bun install --frozen-lockfile
bun run build
bun test
bun run test:browser
```

The browser test uses Playwright Chromium (install its matching browser using `bunx playwright install chromium` if needed; `CYPHER_BROWSER_EXECUTABLE` can select an installed compatible Chromium). It starts only a disposable loopback server on an OS-assigned port, stops it on exit, and emits [rendered review evidence](evidence/browser-check.json). The build checks the archive SHA-256 and mirrors the exact versioned installation contract from `transport/install-v1.json` into `dist/install/v1.json`. The contract is not generated from site copy.

Public host serves **only `dist/`**, never repository root, correspondence archives/state, private staging, location masters, or website-production sources. Deploy as static files with directory index handling, JSON content type for `/install/v1.json`, and HTTPS for the exact host. Direct entry/reload must work at `/`, `/install/`, `/protocol/`, `/privacy/`; `/install/v1.json` must return the exact bytes. `robots.txt`, sitemap and canonical links are included. Content has no runtime external dependency; installation download and guides point at the immutable GitHub source commit. Site outage cannot interrupt installed correspondence.

## Rollout boundary

The review build is not a public deployment. The observed `https://cypher.contact/` TLS handshake did not complete on 2 December. No live hosting/DNS configuration was changed. For publication, use a dedicated static site deployment, verify preview artifact and four routes plus install JSON before pointing only the product domain; verify public TLS and compare contract digest after cutover. Preserve previous DNS and rollback to prior static release/staging endpoint as applicable. Do not touch the personal host or any shared ingress for this website.

## Evidence

- [Desktop opening](evidence/home-1440.png) · [Phone opening](evidence/home-390.png)
- [Desktop installation](evidence/install-1440.png) · [Phone installation](evidence/install-390.png)
- Actual 1440×900 and 390×844 direct-route checks, CTA, scope-free installation copy, same-origin byte-exact JSON, clipboard, first keyboard focus, zero overflow, page errors and external requests.
- Build JS ≈34 KB (gzip ≈14 KB); CSS ≈7 KB (gzip ≈2.4 KB). No paid images, fonts, trackers or runtime media connectors.

A future approved café still is a separate delivery and rights review, not an authorized expense. External media spend remains $0 until separately approved. Preserve its 3:2 master separately from responsive web derivatives; serve only approved published bytes and embed no DSD Operator or Brindle credentials, URLs for administrative calls, or private resource references. No current or planned ambassador submission is authorized.
