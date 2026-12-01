// Release test client only. All fixture credentials arrive on stdin.
import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";
import { UnauthorizedError } from "@modelcontextprotocol/sdk/client/auth.js";
import assert from "node:assert/strict";

const setup = JSON.parse(await Bun.stdin.text());
const endpoint = new URL(setup.url);
const ca = await Bun.file(setup.trust).text();
const trustedFetch = (url, options = {}) => fetch(url, { ...options, tls: { ca } });
const callback = "http://127.0.0.1/cypher-review-callback";
const state = crypto.randomUUID();
let authorization, verifier, tokens;
const provider = {
  redirectUrl: callback,
  clientMetadata: { redirect_uris: [callback], token_endpoint_auth_method: "none" },
  clientInformation: () => ({ client_id: "sdk-review" }),
  state: () => state,
  tokens: () => tokens,
  saveTokens: value => { tokens = value; },
  codeVerifier: () => verifier,
  saveCodeVerifier: value => { verifier = value; },
  redirectToAuthorization: url => { authorization = url; }
};
const options = setup.token
  ? { requestInit: {headers: {Authorization: "Bearer " + setup.token}}, fetch: trustedFetch }
  : { authProvider: provider, fetch: trustedFetch };
const transport = new StreamableHTTPClientTransport(endpoint, options);
let client = new Client({name:"release-review-client",version:"1.0.0"});
try {
  await client.connect(transport);
} catch (error) {
  if (!(error instanceof UnauthorizedError) || !authorization) throw error;
  assert.equal(authorization.origin, setup.issuer);
  const granted = await trustedFetch(authorization, {
    redirect: "manual", headers: {"X-Review-Consent": setup.consent}
  });
  assert.equal(granted.status, 302);
  const redirect = new URL(granted.headers.get("location"));
  assert.equal(redirect.origin + redirect.pathname, callback);
  assert.equal(redirect.searchParams.get("state"), state);
  await transport.finishAuth(redirect.searchParams.get("code"));
  client = new Client({name:"release-review-client",version:"1.0.0"});
  await client.connect(new StreamableHTTPClientTransport(endpoint, options));
}
const {tools} = await client.listTools();
assert.ok(tools.some(tool => tool.name === "cypher_identity"));
const reply = await client.callTool({name:"cypher_identity",arguments:{}});
assert.equal(JSON.parse(reply.content[0].text).id, setup.owner);
await client.close();
console.log(JSON.stringify({toolCount:tools.length,mode:setup.token?"bearer":"authorization-code-pkce"}));
