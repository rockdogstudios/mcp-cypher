# Cypher owner authentication with Brick House

New Cypher installations default to `brick-house-oauth`. Cypher verifies each scoped access token with Brick House and binds the registered pairwise subject to one independent installation. The encrypted book, peer identity, contact handling, one-hour invitations and event transport remain local to Cypher.

## Register the client and resource

Use the frozen [Brick House V1 connection schema](https://github.com/rockdogstudios/brick-house-network-public/blob/54e17b81fbe94401c1d89a55c00a058c6217599a/sui-identity/connection-schema.v1.json). Its SHA-256 is `f51943481f195b8c06163b30bf6e685c9dfa38d7830c9b6834edab49792793d9`.

The issuer operator registers the client with its exact HTTPS callback and resource audience, the approved Cypher scopes, and a separate introspection reader. Reuse the approved Cypher Record Room presentation and logo from the issuer asset bundle. The registered client owns the callback and starts the authorization-code flow with S256 PKCE, state, nonce and its registered client authentication method. It asks for `openid` and the approved Cypher scopes, then holds the scoped access token privately. The owner uses their Brick House passkey and approves the grant. Use the issuer-verified pairwise `sub` to bind the existing owner identity in Cypher.

## Set up or switch the gateway

This example uses a synthetic binding. The fields belong in `Owner` in `gateway.json`, or `owner` in a new setup manifest.

```json
{
  "Mode": "brick-house-oauth",
  "Issuer": "https://auth.brickhouse.network",
  "Introspection": "https://auth.brickhouse.network/introspect",
  "Subject": "verified-pairwise-subject",
  "Resource": "https://cypher.example.invalid/mcp",
  "ClientID": "registered-agent-client",
  "RedirectURI": "https://client.example.invalid/callback",
  "ReaderID": "registered-introspection-reader",
  "Scopes": ["identity.read", "events.read"]
}
```

`-setup` fills in the mode, issuer and introspection endpoint when omitted. Supply the issued introspection credential in the protected credential directory as `brick-house-reader-secret`. The packaged service reads it from `/etc/credstore.encrypted/cypher-brick-house-reader-secret`. Keep the client’s credential with the OAuth client. For a migration, retain the existing `Database`, `OwnerID`, `Listen`, TLS and signing credentials. Remove `AuthDatabase` from the candidate config and keep the prior configuration and auth state available for rollback.

Cypher sends `POST /introspect` with the reader's `client_secret_basic` credentials. The issuer returns an active `at+jwt` access grant with its exact issuer, audience, subject, client ID, token ID, times and scopes. `openid` establishes identity, while Cypher operations require their own granted scopes. Cypher validates the five-minute lifetime and local scope ceiling at each protected read, including event stream replay. Issuer unavailability returns HTTP 503 for owner requests. Peer requests use their original certificate and signed-operation checks.

## Verify before cutover

Confirm issuer discovery, the approved HTTPS callback and audience, a scoped access grant, the real owner's pairwise subject and the existing Record Room presentation on login and consent. Verify scoped MCP discovery and an authorized read, then revoke the grant and confirm the next protected read fails. A registration limited to `openid` cannot grant access to Cypher operations. Upgrade peer clients that need to present a certificate to the new gateway so they send the `cypher-peer/1` ALPN marker. Preserve the pre-cutover artifact and config for rollback.
