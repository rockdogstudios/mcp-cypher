# Public copy audit — four routes

Scope: all public interface text, route titles/descriptions, link labels and destinations, no-JavaScript alternatives, accessible labels and image alt text, agent brief, copy success and fallback messages. This record is not served by the website. The approved Record Room image, styles, layout, release archive, version, protocol and byte-exact `/install/v1.json` remain unchanged.

| Surface | Editorial decision | Verification |
| --- | --- | --- |
| `/` | Retain approved promise and install invitation; describe direct correspondence in user language. No production labels. | Desktop and phone, metadata, accessible image/nav text, no-JS fallback. |
| `/install/` | Remove internal candidate/approval framing and the link to a release review report. Retain honest pre-release version, platform, SHA-256, published checksum, prerequisites and consent/recovery guidance. Agent brief uses the immutable public installation contract so it works independently of website availability. | Desktop/phone, direct entry, exact clipboard brief and digest, actual success and simulated clipboard-unavailable state, metadata, no-JS download/checksum/contract. |
| `/protocol/` | Use readable invitation, approval and receipt/retry language; keep user-facing protocol, wire schema and routing references. | Desktop/phone, direct entry, metadata, no-JS fallback. |
| `/privacy/` | Remove both internal production references. Preserve local storage, peer approval/revocation, host protection/recovery duties, no central message store/site accounts, no site access to correspondence or the installation, and external-link context. | Desktop/phone, direct entry, metadata, no-JS fallback. |
| Shared nav/footer and link destinations | Preserve direct access, source repository, skip link and accessible labels. | All route contexts. |
| `/install/v1.json` | Public machine-readable contract; technical authorization, installation and recovery requirements are not inner prose. Keep exact published bytes. | Source read, SHA-256 byte parity, direct HTTP 200. |

Evidence: [rendered copy inventory](evidence/public-copy-check.json) records all 17 inspected route/state surfaces (eight default at 1440/390, four clipboard success, four no-JS, one clipboard denial) with metadata, accessible text, links, noscript and rendered text. The source regression test and emitted JS/HTML/JSON scan exclude the scoped internal names and release-management wording. Manual review of the actual copy and rendered phone/desktop composition supplements—not replaces—the targeted pattern scan. The site has no authenticated user roles, CMS content, forms or editable data. External linked protocol guides are immutable published technical documentation, not rewritten as part of this frontend copy edit.

The immutable public agent contract URL returned SHA-256 `f943eef78ffcea029d2abd5e1e3d5513c0983e8a6ced8f0ee94f7cba9e18fbc1` matching `/install/v1.json`; the published SHA256SUMS contains the exact archive digest. No installation/provision operation, credentials, media, or public configuration was changed.
