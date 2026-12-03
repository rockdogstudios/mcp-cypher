# Connection study — Record Room owner review

## Recovered agreement

The [29 November commission change `234a2e1`](https://github.com/rockdogstudios/mcp-cypher/commit/234a2e199e79b2df8f9ec21868305a6b1c5cec5c) extended the invitation lifetime from 30 seconds to five minutes and specified a glanceable scan-ready contact card with a five-minute countdown. It was a presentation layer over the same single-use, mutually approved invitation, not a new registration system. The scanner can bring the invitation to its own Cypher installation; no keys, owner credentials, contact history or automatic registration. Expired or consumed invitations fail safely. The [current commission](../../Commission.md), historical proposals and [protocol v1](../../protocol/v1/README.md) retain this journey. The commission designated live card implementation as optional/separately scoped; the present owner request is for a public illustrative demonstration, not a live card or scanner implementation.

| Moment | Existing capability | Illustrative presentation |
| --- | --- | --- |
| Offer | Owner MCP `offer`, private single-use 300-second invitation | A personal agent responds to “Show my invitation” with a QR and fixed `5:00` at-creation example. The symbol is scannable but contains only the harmless sentence `CYPHER EXAMPLE ONLY. NO LIVE INVITATION.` No URL, secret, token, actual offer, endpoint or owner data. |
| Consent and approval | Claimant consents and sends `claim`; issuer reads exact `claimant` and explicitly `approve`s; authenticated reciprocal `register` completes | Explanatory line says the other person scans into their own agent and consents. Second screen shows the issuer's agent and their explicit approval, then connected. The display is not a shipped QR scanner, timer or contact manager UI. |
| Correspond | Owner `send` queues for one active relationship, `deliver` verifies receipt; other owner can independently reply, `inbox` reads | Same person's agent displays fictional request, delivery and reply after successful registration. No sending, privacy access, peer enrollment, live receipt or active controls. Name and dialogue are synthetic, not a fixed café character. |

## Visual treatment

Preserve A01 and the cinematic entrance, including its unaltered master, crop, geography, lighting, glyph, typography and threshold action. The phone moments belong to the existing short conversation after the dark transition from the room, not on top of the photography. A pair of code-native handset silhouettes uses warm walnut edge highlights and the existing dark olive, oxblood, sage and amber language; the second is slightly lower as a temporal continuation. On narrow screens the two moments follow one another vertically at a readable size. No generic product feature cards, browser dashboard, fake active controls, additional image generation, or new dependencies. Both screens are labeled examples and the QR is explicitly non-live; this introduces no new Cypher protocol capability. The original direct connection and documentation routes remain unchanged.

The QR is an inline SVG generated once from the safe text with the installed `qrencode` utility, level M and four-module quiet zone. No library or external asset is fetched in the browser. [Desktop passage](evidence/connection-1440.png) · [phone passage](evidence/connection-390.png) · [no-JS passage](evidence/connection-no-js-390.png). [Independent decode receipt](evidence/qr-decode-check.json) uses actual desktop/mobile/no-JS screenshots; optional verify with `python3 scripts/verify-example-qr.py` on the review machine (existing ffmpeg/libzbar). Owner visual/legal acceptance and public cutover hold remain in force.

## Native.6 beta update

The exact published native.6 contract specifies single-use one-hour (3600-second) invitations and native agent QR presentation. The public example now shows `60:00` and remains an inert illustrative screen, never a real invitation. Independent external cross-server messaging remains unverified. No actual owner contact, data or offer is exposed in this static site.
