# Brick House OAuth integration candidate

The opt-in `brick-house-oauth` mode makes Brick House the **sole owner authorization authority for that installation**. It does not run a local authorization server or accept local bearer grants. Existing configurations and the published beta.4 distribution are unchanged until an approved cutover. The Cypher identity, encrypted book, contact handling, one-hour invitations, peer TLS and event transport remain installation-local.

## Contract and operator registration

Canonical frozen [connection schema](https://github.com/rockdogstudios/brick-house-network-public/blob/54e17b81fbe94401c1d89a55c00a058c6217599a/sui-identity/connection-schema.v1.json), verified against `main`: commit `54e17b81fbe94401c1d89a55c00a058c6217599a`; SHA-256 `f51943481f195b8c06163b30bf6e685c9dfa38d7830c9b6834edab49792793d9`.

The issuer operator registers each installation's exact HTTPS audience and approved client callback, scope labels, separate reader ID and approved Cypher display name, logo and appearance. Reuse the already approved Cypher client presentation and logo in the existing Brick House registration, including its existing asset digests; no new artwork or duplicate asset bundle in Cypher. The canonical issuer resolves presentation and logo by the registered interaction client ID. The registration is operator-reviewed, not an arbitrary client-supplied theme. The client performs code authorization with S256 PKCE, state and (for OIDC) nonce, authenticates according to its registered client type, and stores the five-minute access token privately. No dynamic registration, refresh tokens, exchanged holder personal data or vault access. Cypher is the resource server, not the client callback handler. The registered MCP client owns the callback.

Use the operator-confirmed pairwise subject as the authority binding for the existing local owner. Never derive this binding from an unverified token or overwrite the correspondence identity. The following is synthetic configuration, not a live registration:

```json
{
  "Mode": "brick-house-oauth",
  "Issuer": "https://auth.brickhouse.network",
  "Introspection": "https://auth.brickhouse.network/token/introspection",
  "Subject": "synthetic-pairwise-owner",
  "Resource": "https://cypher.example.invalid/mcp",
  "ClientID": "cypher-fixture",
  "RedirectURI": "https://cypher.example.invalid/callback",
  "ReaderID": "cypher-inspector-fixture",
  "Scopes": ["events.read"]
}
```

This is the `Owner` object of the gateway configuration (or `owner` in a new setup manifest). Provision `brick-house-reader-secret` through the installation's protected credential directory, independently of the client credential and storage/signing keys. Configure the unit credential for that mode rather than the embedded OAuth key, and omit `AuthDatabase`, `client` and `bootstrap_file` for a new Brick House installation. Do not delete existing auth state during migration.

Cypher checks the authenticated introspection response for active Bearer grant, exact issuer, audience, client, pairwise subject, lifetime and local scope ceiling on each protected request, including repeated event reads. Brick House verifies signature, token type and revocation at introspection. Issuer unavailability denies owner access without disabling independently authenticated peer routes. All metadata is scoped to the approved resource; no local authority fallback.

## Activation gate

Before changing any live configuration, verify the issuer's HTTPS health/discovery, exact operator-approved registration and callback metadata, the existing Cypher client-specific presentation and logo during ordinary login and consent, genuine owner consent and subject binding, protected per-installation reader credential, and compatible agent support. Run an approved end-to-end check with synthetic records; keep the prior known-good configuration, artifact and auth state for rollback. Do not switch traffic or issue a new distribution until these checks pass. Existing standalone instructions remain applicable to the published pre-cutover release.
