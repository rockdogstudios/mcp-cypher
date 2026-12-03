# Cypher — styled owner access review

**Candidate `0.1.0-rc.3.auth.2` · actual functional/auth visual acceptance evidence · owner approval and production HOLD.** This is a direct refinement of the isolated owner authentication candidate `7053cb3d4bf8444c5beaeac0dc05e684bdb7f1f7`, not a new correspondence frontend or a change to the published RC.2 release.

## Approved world into the actual application

In the Record Room, the warm lamp, olive walls, walnut edge, low-key light and threshold mark make a private, deliberate encounter feel natural. On the actual access screen, the room becomes an atmospheric pane beside the owner's access desk. The task is primary: the cream serif heading, sage guidance, clearly readable input, amber threshold action and explicitly named permission controls are not marketing overlays. The consent view reads as a compact ruled ledger; the populated management view aligns scopes and owner-controlled revocation/retirement actions rather than repeating generic cards. On narrow screens the room becomes a shallow strip while the actual forms and decisions occupy the available width. Longer lists scroll naturally.

The frontend coordinator confirmed the approved source and separate client scope:

- Record Room A01 original 1536×1024 PNG SHA-256 `6291e1b5f62a926cf30e9d5237df638357eb49f04c7b7b29ebb8f9f178eb407b`; derivatives in `website/editorial/opening-time/delivery.json`.
- The single identical approved 900×600 WebP from promotional PR #1 head `4bda585` is now embedded at `transport/own/record-room.webp`, SHA-256 `6d6ed890a451bfb229d0e846f40008cfab2c6ac7865dd521b95ba9006607f847`. Only its displayed interface crop changes; there are no generated, relit or altered source pixels.
- The original room arch/two seats and threshold arrow are reproduced from `website/public/src/Glyph.tsrx` and the editable glyph master. The original public visual composition and PR are unchanged.
- Canonical RDS art direction and development guidance used via the RDS MCP. The application palette is identical to the approved public `site.scss`: ground **#1b211a**, shadow **#131913**, walnut **#3c3028**, oxblood **#70383c**, cream **#f3e8d7**, sage **#c0cbbf**, amber **#f0c68e**, line **#59604f**. Retain Charter/Georgia serif headings, Ubuntu Sans/system sans interface text, monospace exact identifiers, restrained thresholds and accessible focus/hit areas.

SCSS source is `transport/own/owner.scss`; compiled CSS is checked in because the distributed single Go gateway has no JS build/runtime dependency. Regenerate with the existing public project's pinned Sass 1.108.2 CLI through Bun: `bun <installed-sass>/sass.js --no-source-map --style=compressed transport/own/owner.scss transport/own/owner.css`. This is a presentation-only refinement of the existing standalone native WebAuthn page, not a new general reactive client or a framework migration. Future full private frontend follows the approved RDS stack.

## Auth and runtime boundary

The owner page is still the gateway's real native WebAuthn/consent app. The HTML, CSS and presentation JS retain existing server-confirmed states, exact client/resource/callback/scope information, POST form/CSRF, native passkey ceremonies, grant and passkey management actions, and same-origin requests. Only the static embedded stylesheet/image routes and the narrow same-origin image CSP source were added; no provider, schema, peer wire, scopes, session, token, enrollment, consent or recovery server logic was changed. No browser storage, external fonts or third-party asset requests. The asset and header test checks exact approved bytes, content types, no-store/nosniff and existing CSP restrictions.

## Exact evidence

Package SHA-256: `3bd1b761ecbcc13c439f31ccfe025938a1997b0c52676760b308eab6e39f58f1` (18,119,981 B). The stylesheet is 9,488 B and the room derivative is 86,026 B; the new complete package grew 89,206 B compared with auth.1. The Go library pins remain unchanged.

- Nine real application states (including blank protected enrollment, actual error, native sign-in, empty grants, full/restricted OAuth permission requests, real populated grants, secondary passkey and revocation) captured in Chrome with virtual WebAuthn credentials at 1280×800 and 390×844: 18 PNGs. Longer mobile lists use full-page capture to include the actual scrolling content, not an image edit.
- Each state verified image decode, approved ground color, no horizontal overflow and 44px minimum vertical controls at 1280, 390 and 320px widths. All visible populated controls fit the desktop viewport, including two grants and two passkeys. Checked normal keyboard focus, reduced-motion handling, empty enrollment rejection and no external asset requests.
- Actual native owner lifecycle plus official MCP SDK 1.29.0 discovery/authorization and scoped tool call passed; renewal, retirement, revocation, recovery and independent peer delivery through owner outage and encrypted correspondence restoration passed.
- Original package readiness: 21 Python tests passed and one separately run browser case was skipped there (22 distinct Python cases passed across the two harnesses); nine named Go tests passed, including static asset boundary. Go vet and module verification passed. Existing pinned SDK 1.27.1 external-issuer and local-bearer compatibility, peer routing/enrollment/correspondence worked unchanged.
- Isolated tests used the exact packaged gateway, synthetic certificates/credentials and real offline browser with virtual authenticators. No real data or secret codes in screenshots. Physical device passkey acceptance is still a separate gate.

Reproduce screenshot evidence using the documented `scripts/check-owner-auth` with an existing empty owner-approved capture directory in `CYPHER_OWNER_CAPTURE_DIR`; the script mounts only that output directory plus its disposable fixture/tool inputs. Screenshots are off by default, but viewport/interaction assertions still run. No screenshot of the native OS authenticator or OAuth callback is synthesized.

## Separate functional client deliverables

1. **Owner access (this candidate):** actual styled enrollment, sign-in, consent and grants/passkeys. Await owner visual acceptance and independent auth/security/physical-passkey gates.
2. **Private Black Book:** contacts, search, notes/history and correspondence view over the existing scoped MCP data, with explicit owner actions. Missing client remains a distinct deliverable; preserve the `handoffs/ryanprentiss-me/BLACK-BOOK-ACCEPTANCE.md` service/tool and independent acceptance gate. Carry the palette, typography, rules, compact live lists and original glyphs—not the promotional phone illustration.
3. **Working mobile QR:** preserve `handoffs/ryanprentiss-me/QR-CLIENT-SCOPE.md`'s real five-minute single-use invitation/expiry, confidential lossless encoding and scanner, real receiving-owner consent and reciprocal registration, plus independent two-device synthetic scanning and enrollment checks. Do not show an actual QR invitation in review/public media; the promotional example is not the application. No wallet, automatic enrollment or new peer authority.

No new artwork, external dependency, paid service, correspondence client mockup, protocol changes, public site edits, PR publication or production deployment. Both remaining functional clients must pass their own actual application acceptance; auth visual acceptance does not imply the complete Cypher client is finished.
