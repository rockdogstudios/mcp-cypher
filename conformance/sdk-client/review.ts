// Release test client only. Fixture credentials arrive on stdin. The embedded
// authorization-code/PKCE lifecycle is exercised by owner-browser.mjs.
import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";
import assert from "node:assert/strict";
const setup = JSON.parse(await Bun.stdin.text());
const ca = await Bun.file(setup.trust).text();
assert.ok(setup.token);
const transport = new StreamableHTTPClientTransport(new URL(setup.url), {
  requestInit: {headers: {Authorization:"Bearer " + setup.token}},
  fetch: (url, options = {}) => fetch(url, {...options, tls:{ca}})
});
const client = new Client({name:"release-review-client",version:"1.0.0"});
await client.connect(transport);
const {tools} = await client.listTools();
assert.ok(tools.some(tool => tool.name === "cypher_identity"));
const reply = await client.callTool({name:"cypher_identity",arguments:{}});
assert.equal(JSON.parse(reply.content[0].text).id,setup.owner);
await client.close();
console.log(JSON.stringify({toolCount:tools.length,mode:"bearer"}));
