# Cypher installation and owner access

Cypher v1 is an independent peer correspondence protocol. The reference installation runs its own native gateway, encrypted Black Book and built-in owner authorization on an authorized server. No central identity or correspondence server is required. Independently implemented peers use the documented signed wire exchange, regardless of their own local owner-auth implementation.

## One installation, one owner

Use the [agent-driven standalone guide](standalone.md), the immutable release digest, and an owner-approved server with a trusted HTTPS origin. The agent prepares private credentials and a new layout, chooses the authorized client and exact scopes, and asks for one deployment decision. Built-in passkey verification and explicit authorization must actually occur; host administration alone is not proof of owner identity. The client must have protected storage for its renewable access grant. A previously independently authorized local bearer grant may be explicitly retained, never used to avoid verification. The reference installation provides its own owner authority.

| Route | Authorization |
|---|---|
| `GET <resource>/install/v1` | Public static versioned installation contract, not enrollment permission |
| OAuth protected-resource and authorization-server metadata | Public discovery, no private book data |
| `<resource>` Streamable HTTP MCP and `POST <resource>/v1/owner/<operation>` | Valid owner-specific scoped access token, verified by this installation |
| `GET <resource>/v1/owner/events` (SSE; [event subscriptions](black-book.md#owner-event-subscriptions)) | Owner-scoped bearer grant with explicit `events.read` |
| Peer invitation redemption and claim | Existing short-lived single-use invitation / signed proof, not owner enrollment |
| Registration, correspondence, profile/reference and endpoint operations | Existing exact relationship and peer TLS/signature/per-operation consent checks |

Owner auth, peer signing identity and storage encryption credentials are distinct. Separate service UID, credentials, encrypted database and canonical HTTPS origin for each owner. No public dynamic account/client creation. The HTTPS listener implements TLS 1.3 and must see the original peer certificate; any existing ingress must preserve it by direct TLS or Layer-4 passthrough. Use the documented host credential store and protect existing unrelated services; no plaintext fallback.

Actual owner device verification, protected client storage, trusted ingress and host authority are required. The wire schemas and peer operations are independent of local authentication.

[Standalone installation](standalone.md) · [Wire protocol](README.md) · [Agent-readable contract](../../transport/install-v1.json) · [Recovery](RECOVERY.md)
