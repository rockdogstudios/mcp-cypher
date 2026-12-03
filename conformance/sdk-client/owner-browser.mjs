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
const captureDir=process.env.CYPHER_OWNER_CAPTURE_DIR;
const captures=new Set();
let externalRequests=0;
async function reviewScreen(name, mobile=true) {
  if(captures.has(name)) return;
  captures.add(name);
  // Check the real browser side of the installed gateway, never a mock page.
  await page.locator(".room img").evaluate(img=>img.decode());
  if(await page.locator("#bootstrap").inputValue()!=="") throw Error("refusing screenshot with populated input");
  const check=async(width,height,suffix)=>{
    await page.setViewportSize({width,height});
    const valid=await page.evaluate(()=>{
      const image=document.querySelector(".room img");
      const controls=[...document.querySelectorAll("button,input:not([type=hidden])")].filter(el=>el.getClientRects().length);
      const bootstrap=document.getElementById("bootstrap");
      const hiddenBootstrap=bootstrap.type==="hidden" && bootstrap.hidden && bootstrap.getClientRects().length===0 && !bootstrap.labels?.length && !document.querySelector('label[for="bootstrap"]');
      const visibleEnrollmentFields=[...document.querySelectorAll("#enroll input:not([type=hidden]),#enroll textarea,#enroll [contenteditable=true]")].filter(el=>el.getClientRects().length);
      return hiddenBootstrap && visibleEnrollmentFields.length===0 && image.naturalWidth===900 && image.naturalHeight===600 &&
        getComputedStyle(document.documentElement).backgroundColor==="rgb(27, 33, 26)" &&
        document.documentElement.scrollWidth<=innerWidth &&
        controls.every(el=>el.getBoundingClientRect().height>=44);
    });
    if(!valid || externalRequests!==0) throw Error("styled viewport check failed: "+name+" "+width);
    if(width===1280) {
      const allVisible=await page.evaluate(()=>[...document.querySelectorAll("button,input:not([type=hidden])")].filter(el=>el.getClientRects().length).every(el=>el.getBoundingClientRect().bottom<=innerHeight));
      if(!allVisible) throw Error("desktop fixture control below viewport: "+name);
    }
    if(captureDir && suffix!=="-narrow-check") await page.screenshot({path:captureDir+"/"+name+suffix+".png",fullPage:suffix==="-mobile",animations:"disabled"});
  };
  await check(1280,800,"");
  if(mobile) await check(390,844,"-mobile");
  await check(320,700,"-narrow-check");
  await page.setViewportSize({width:1280,height:800});
}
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
async function register(code, first=false) {
  // Private synthetic agent automation: set only the hidden DOM value; no
  // visible field, URL, keystrokes, trace or credential output.
  await page.locator("#bootstrap").evaluate((element,value)=>{
    if(element.type!=="hidden" || !element.hidden || element.getClientRects().length) throw Error("bootstrap must remain hidden");
    element.value=value;
  },code);
  await page.getByRole("button",{name:"Create passkey"}).click();
  await page.getByRole("button",{name:"Sign in with passkey"}).waitFor();
  if(await page.locator("#bootstrap").inputValue()!=="") throw Error("bootstrap not cleared after private handoff");
  if(first) await reviewScreen("02-passkey-sign-in");
  await login();
}
async function consentOnPage(command) {
  // Inspect the actual owner consent surface instead of bypassing it.
  const pageScopes=(await page.locator("#scopes").textContent()).replace("Requested permissions: ","");
  if (!(await page.locator("#client").textContent()).includes(command.client) ||
      JSON.stringify(pageScopes.split(" ").sort())!==JSON.stringify(command.scopes.split(" ").sort()) ||
      !(await page.locator("#resource").textContent()).includes(command.resource) ||
      !(await page.locator("#redirect").textContent()).includes(callback)) throw Error("consent mismatch");
  phase="authorization-consent";
  await reviewScreen(command.client==="synthetic-full"?"04-agent-consent-full":"05-agent-consent-restricted");
  await Promise.all([page.waitForURL(url=>url.origin+url.pathname===callback),page.getByRole("button",{name:"Approve these permissions"}).click()]);
  const result=new URL(page.url()).searchParams;
  return {code:result.get("code"),state:result.get("state"),iss:result.get("iss"),error:result.get("error")};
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
        else { externalRequests++; await route.abort(); }
      });
      page=await context.newPage();
      page.setDefaultTimeout(15000);
      page.on("response", response=>{ if(new URL(response.url()).pathname==="/oauth/consent") consentStatus=response.status(); });
      page.on("dialog", dialog=>dialog.accept());
      cdp=await context.newCDPSession(page);
      await cdp.send("WebAuthn.enable");
      await device();
      await page.goto(command.url || issuer+"/oauth/owner");
      await page.getByRole("button",{name:"Create passkey"}).waitFor();
      await reviewScreen("01-passkey-enrollment");
      // Keyboard navigation must skip the hidden agent value entirely.
      await page.getByText("Confirm your device to continue.",{exact:true}).waitFor();
      if(await page.locator("#bootstrap").isVisible()) throw Error("owner-facing bootstrap must not be visible");
      await page.keyboard.press("Tab");
      const focusVisible=await page.locator("#register").evaluate(button=>document.activeElement===button && getComputedStyle(button).outlineStyle!=="none");
      if(!focusVisible) throw Error("enrollment keyboard focus check failed");
      await page.emulateMedia({reducedMotion:"reduce"});
      const reduced=await page.locator("#register").evaluate(button=>getComputedStyle(button).transitionDuration==="0s");
      if(!reduced) throw Error("reduced-motion preference not honored");
      await page.emulateMedia({reducedMotion:"no-preference"});
      // Ordinary empty-input validation, without exposing any credentials.
      await page.getByRole("button",{name:"Create passkey"}).click();
      await page.getByText("Passkey ceremony not completed. Retry using your device.",{exact:true}).waitFor();
      await reviewScreen("01b-enrollment-error");
      await register(command.bootstrap,true);
      if (command.url) return await consentOnPage(command);
      await page.getByText("No approved agents yet.",{exact:true}).waitFor();
      await reviewScreen("03-owner-empty-grants");
      return {};
    case "approve": {
      phase="authorization-page";
      await page.goto(command.url);
      phase="authorization-passkey";
      await login();
      return await consentOnPage(command);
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
      await page.locator("#grants li").filter({hasText:"synthetic-read"}).waitFor();
      await reviewScreen("06-owner-grants-and-passkeys");
      await device();
      await page.getByRole("button",{name:"Add another passkey"}).click();
      await page.getByRole("button",{name:"Sign in with passkey"}).waitFor();
      await login();
      if (await page.locator("#passkeys li").count()!==2) throw Error("secondary credential not persisted");
      await reviewScreen("07-secondary-passkey-management");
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
      await reviewScreen("08-owner-grant-revoked");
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
