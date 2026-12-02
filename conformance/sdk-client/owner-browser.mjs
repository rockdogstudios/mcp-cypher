// Disposable Chromium WebAuthn fixture. No real authenticator, account,
// network destination, or persisted browser profile. Use Bun and Playwright.
import {createInterface} from "node:readline";
const {chromium} = await import(process.env.CYPHER_PLAYWRIGHT_MODULE || "playwright");
const browser = await chromium.launch({
  executablePath: process.env.CYPHER_CHROMIUM,
  headless: true,
  args: ["--no-sandbox", "--ignore-certificate-errors", "--disable-background-networking", "--disable-component-update", "--no-default-browser-check", "--no-proxy-server"],
});
let context, page, cdp, authenticator, issuer, phase, consentStatus;
let callback;
async function device() {
  if (authenticator) await cdp.send("WebAuthn.removeVirtualAuthenticator", {authenticatorId: authenticator});
  ({authenticatorId:authenticator} = await cdp.send("WebAuthn.addVirtualAuthenticator", {options:{
    protocol:"ctap2", ctap2Version:"ctap2_1", transport:"internal",
    hasResidentKey:true, hasUserVerification:true, isUserVerified:true, automaticPresenceSimulation:true,
  }}));
}
async function login() {
  await page.getByRole("button",{name:"Sign in with passkey"}).click();
  await page.getByText("Owner verified.",{exact:true}).waitFor();
}
async function register(code) {
  await page.locator("#bootstrap").fill(code);
  await page.getByRole("button",{name:"Create passkey"}).click();
  await page.getByRole("button",{name:"Sign in with passkey"}).waitFor();
  await login();
}
async function execute(command) {
  switch(command.op) {
    case "start":
      issuer=command.issuer;
      callback=command.callback;
      context=await browser.newContext({ignoreHTTPSErrors:true});
      await context.route("**/*", async route => {
        const url=new URL(route.request().url());
        if (url.origin===issuer) await route.continue();
        else if (url.origin+url.pathname===callback) await route.continue();
        else await route.abort();
      });
      page=await context.newPage();
      page.setDefaultTimeout(15000);
      page.on("response", response=>{ if(new URL(response.url()).pathname==="/oauth/consent") consentStatus=response.status(); });
      page.on("dialog", dialog=>dialog.accept());
      cdp=await context.newCDPSession(page);
      await cdp.send("WebAuthn.enable");
      await device();
      await page.goto(issuer+"/oauth/owner");
      await register(command.bootstrap);
      return {};
    case "approve": {
      phase="authorization-page";
      await page.goto(command.url);
      phase="authorization-passkey";
      await login();
      // Inspect the actual owner consent surface instead of bypassing it.
      const pageScopes=(await page.locator("#scopes").textContent()).replace("Requested permissions: ","");
      if (!(await page.locator("#client").textContent()).includes(command.client) ||
          JSON.stringify(pageScopes.split(" ").sort())!==JSON.stringify(command.scopes.split(" ").sort()) ||
          !(await page.locator("#resource").textContent()).includes(command.resource) ||
          !(await page.locator("#redirect").textContent()).includes(callback)) throw Error("consent mismatch");
      phase="authorization-consent";
      await Promise.all([page.waitForURL(url=>url.origin+url.pathname===callback),page.getByRole("button",{name:"Approve these permissions"}).click()]);
      const result=new URL(page.url()).searchParams;
      return {code:result.get("code"),state:result.get("state"),iss:result.get("iss"),error:result.get("error")};
    }
    case "sdk": {
      const path=process.env.CYPHER_OWNER_SDK_MODULE;
      if(!path) throw Error("missing SDK fixture");
      const {Client}=await import(path+"/dist/esm/client/index.js");
      const {StreamableHTTPClientTransport}=await import(path+"/dist/esm/client/streamableHttp.js");
      const {UnauthorizedError}=await import(path+"/dist/esm/client/auth.js");
      const state=crypto.randomUUID();
      let authorization, verifier, tokens;
      const provider={
        redirectUrl:callback,
        clientMetadata:{redirect_uris:[callback],token_endpoint_auth_method:"none",scope:command.scopes},
        clientInformation:()=>({client_id:command.client}),
        state:()=>state,tokens:()=>tokens,saveTokens:value=>{tokens=value},
        codeVerifier:()=>verifier,saveCodeVerifier:value=>{verifier=value},
        redirectToAuthorization:url=>{authorization=url},
      };
      const ca=await Bun.file(command.trust).text();
      const trustedFetch=(url,options={})=>fetch(url,{...options,tls:{ca}});
      const options={authProvider:provider,fetch:trustedFetch};
      const transport=new StreamableHTTPClientTransport(new URL(command.resource),options);
      let client=new Client({name:"cypher-native-review",version:"1.0.0"});
      phase="sdk-discovery";
      try{await client.connect(transport);}
      catch(error){
        if(!(error instanceof UnauthorizedError) || !authorization || authorization.origin!==issuer) throw error;
        const consent=await execute({...command,op:"approve",url:authorization.toString()});
        if(consent.state!==state || consent.iss!==issuer || !consent.code) throw Error("SDK callback verification failed");
        phase="sdk-token-exchange";
        await transport.finishAuth(consent.code);
        client=new Client({name:"cypher-native-review",version:"1.0.0"});
        await client.connect(new StreamableHTTPClientTransport(new URL(command.resource),options));
      }
      phase="sdk-mcp";
      const {tools}=await client.listTools();
      const reply=await client.callTool({name:"cypher_identity",arguments:{}});
      if(JSON.parse(reply.content[0].text).id!==command.owner || !tools.some(t=>t.name==="cypher_identity")) throw Error("SDK identity mismatch");
      await client.close();
      if(!tokens?.access_token || !tokens?.refresh_token) throw Error("SDK grant missing");
      return {tokens,toolCount:tools.length};
    }
    case "second":
      await page.goto(issuer+"/oauth/owner");
      await login();
      await device();
      await page.getByRole("button",{name:"Add another passkey"}).click();
      await page.getByRole("button",{name:"Sign in with passkey"}).waitFor();
      await login();
      if (await page.locator("#passkeys li").count()!==2) throw Error("secondary credential not persisted");
      await page.getByRole("button",{name:"Retire",exact:true}).click();
      await page.getByRole("button",{name:"Sign in with passkey"}).waitFor();
      await login();
      if (await page.locator("#passkeys li").count()!==1) throw Error("credential retirement not persisted");
      return {};
    case "revoke":
      await page.goto(issuer+"/oauth/owner");
      await login();
      await page.locator("#grants li").filter({hasText:command.client}).getByRole("button",{name:"Revoke",exact:true}).click();
      await page.locator("#grants li").filter({hasText:command.client}).waitFor({state:"detached"});
      return {};
    case "recover":
      await page.goto(issuer+"/oauth/owner");
      await register(command.bootstrap);
      return {};
    default: throw Error("unknown fixture operation");
  }
}
const lines=createInterface({input:process.stdin,crlfDelay:Infinity});
try {
  for await(const line of lines) {
    try {
      phase="initial";consentStatus=null;
      const result=await execute(JSON.parse(line));
      console.log(JSON.stringify({ok:true,...result}));
    } catch(error) {
      // Only fixed error categories/statuses are reported; no credentials or URLs.
      const url = page ? new URL(page.url()) : null;
      console.log(JSON.stringify({ok:false,error:error.name,stage:JSON.parse(line).op,phase,
        location:url?.origin+url?.pathname===callback ? "callback" : url?.origin===issuer ? url.pathname : "other",
        oauthError:url?.searchParams.get("error"),consentStatus,
        consentMessage:url?.pathname==="/oauth/consent" ? await page.locator("body").textContent({timeout:1000}).then(body=>["same-origin owner POST required","verified owner consent required","form POST required","owner authority unavailable","explicit consent required"].find(v=>body.trim()===v)||"other").catch(()=>null) : null,
        status:page ? await page.locator("#message").textContent({timeout:1000}).catch(()=>null) : null}));
    }
  }
} finally { await browser.close(); }
