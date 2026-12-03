import { chromium } from 'playwright';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { strict as assert } from 'node:assert';
import { release, archive, offlineAdmin, offlineArchive, checksum, distributionPath, contractPath, agentBrief } from '../src/release';
import { recordRoom } from '../src/media';
import { createHash } from 'node:crypto';

const root = resolve(import.meta.dirname, '../dist');
const evidence = process.env.CYPHER_BROWSER_EVIDENCE ? resolve(process.env.CYPHER_BROWSER_EVIDENCE) : resolve(import.meta.dirname, '../evidence');
await mkdir(evidence, { recursive: true });
const knownPages = new Set(['/', '/install/', '/protocol/', '/privacy/', '/terms/']);
const discoveryPaths = new Set(['/llms.txt','/robots.txt','/sitemap.xml',distributionPath,checksum,archive,offlineArchive,'/install/README.md','/install/RECOVERY.md']);
const delivery = JSON.parse(await readFile(resolve(import.meta.dirname,'../../editorial/opening-time/delivery.json'),'utf8'));
const mediaPaths = new Set<string>(delivery.derivatives.map((asset:{url:string})=>asset.url));
const reviewBase = process.env.CYPHER_BROWSER_BASE;
if (reviewBase && !/^http:\/\/127\.0\.0\.1:\d+$/.test(reviewBase)) throw new Error('Browser review must be an explicit loopback URL');
const server = reviewBase ? undefined : Bun.serve({hostname:'127.0.0.1',port:0,fetch(req){
  const path = new URL(req.url).pathname;
  if (knownPages.has(path)) return new Response(Bun.file(`${root}${path}index.html`));
  if (path === contractPath || discoveryPaths.has(path) || mediaPaths.has(path) || /^\/assets\/[\w.-]+\.(css|js)$/.test(path)) return new Response(Bun.file(`${root}${path}`));
  return new Response('Not found', {status:404});
}});
const base = reviewBase || `http://127.0.0.1:${server!.port}`;
let browser;
try {
  browser = await chromium.launch({headless:true, executablePath:process.env.CYPHER_BROWSER_EXECUTABLE || undefined});
  const checks = [];
  const publicCopy = [];
  const semanticParity = new Map<string,unknown>();
  const forbidden = /\b(?:placeholder|lorem ipsum|owner-approved installation|verified standalone linux candidate|pre-release candidate|review verification evidence|staging only|internal project|editorial review)\b|\/REVIEW\.md/i;
  const productDownloadFraming = /\b(?:download|install cypher|self-hosted correspondence component|cypher is a pre-release|product overview)\b/i;
  const routes = [['/','Between you and yours.'],['/install/','Get started with Cypher.'],['/protocol/','Two ends. One connection.'],['/privacy/','Yours stays yours.'],['/terms/','Terms & licensing.']];
  async function semanticContent(page: any) {
    return page.evaluate(()=>({
      title:document.title,
      mainCount:document.querySelectorAll('#app main').length,
      blocks:Array.from(document.querySelectorAll('#app main h1,#app main h2,#app main h3,#app main p,#app main li,#app main blockquote,#app main code'),el=>({tag:el.tagName,text:(el.textContent||'').replace(/\s+/g,' ').trim()})).filter(x=>x.text),
      links:Array.from(document.querySelectorAll('#app a[href]'),el=>({text:(el.textContent||'').replace(/\s+/g,' ').trim(),href:el.getAttribute('href')})),
      images:Array.from(document.querySelectorAll('#app img'),el=>({alt:el.getAttribute('alt'),src:el.getAttribute('src'),srcset:el.getAttribute('srcset')})),
      illustrations:Array.from(document.querySelectorAll('#app svg[role=img]'),el=>({label:el.getAttribute('aria-label'),viewBox:el.getAttribute('viewBox'),path:el.querySelector('path')?.getAttribute('d')})),
    }));
  }
  async function auditRoute(page: any, route: string, width: number, state: string) {
    const copy = await page.evaluate(()=>({title:document.title,description:document.querySelector('meta[name=description]')?.getAttribute('content')||'',text:document.body.innerText,accessible:Array.from(document.querySelectorAll('[aria-label],img[alt]'),el=>el.getAttribute('aria-label')||el.getAttribute('alt')||''),links:Array.from(document.querySelectorAll('a[href]'),el=>el.getAttribute('href')||''),noscript:document.querySelector('noscript')?.textContent||''}));
    assert(!forbidden.test(JSON.stringify(copy)),`Internal copy at ${route} ${state}`);
    assert(!productDownloadFraming.test(JSON.stringify(copy)),`Product-download framing at ${route} ${state}`);
    assert(copy.title && copy.description && copy.text.trim(),`Missing public copy ${route} ${state}`);
    publicCopy.push({route,width,state,...copy});
  }
  async function verifyConnectionStudy(page: any, suffix: string) {
    const study=page.locator('.connection-study');
    assert.equal(await study.locator('.phone-device').count(),2);
    assert.equal(await study.locator('.phone-heading span').filter({hasText:/^Example$/}).count(),2);
    assert.equal(await study.locator('button,input,form,a[href],[tabindex]').count(),0,'Illustrative phones must not simulate live controls');
    assert(await study.getByText('Illustrative screens.',{exact:true}).isVisible());
    assert(await study.getByText('No live invitation',{exact:false}).isVisible());
    assert(await study.getByText('At creation · single use',{exact:true}).isVisible());
    assert.match(await study.locator('.invitation-clock').textContent(),/^60:00/);
    assert(await study.locator('.phone-utterance').filter({hasText:'Approve Alex.'}).isVisible());
    assert(await study.locator('.phone-utterance').filter({hasText:'Tell Alex I saved a seat.'}).isVisible());
    assert(await study.locator('.phone-utterance').filter({hasText:'On my way.'}).isVisible());
    const qr=study.getByRole('img',{name:'Example QR code. Scanning reveals example-only text, not a live invitation.'});
    assert.equal(await qr.getAttribute('viewBox'),'0 0 37 37');
    const qrSize=await qr.boundingBox();assert(qrSize&&qrSize.width>=130&&Math.abs(qrSize.width-qrSize.height)<1);
    await page.locator('.conversation').screenshot({path:`${evidence}/connection-${suffix}.png`,scale:'css'});
    await qr.screenshot({path:`${evidence}/qr-${suffix}.png`,scale:'css'});
    return {illustrativeScreens:2,qrWidth:Math.round(qrSize.width),static:'pass',mutualConsent:'pass',sampleCorrespondence:'pass'};
  }
  for (const viewport of [{width:1440,height:900},{width:390,height:844}]) {
    const context = await browser.newContext({viewport,deviceScaleFactor:2,reducedMotion:'reduce',permissions:['clipboard-read','clipboard-write']});
    const page = await context.newPage();
    const errors:string[] = [];
    const external:string[]=[];
    page.on('pageerror', (err) => errors.push(err.message));
    page.on('console',msg=>{if(msg.type()==='error'||/hydration mismatch|hydration failed/i.test(msg.text())) errors.push(msg.text());});
    page.on('request', req => {if (!req.url().startsWith(base)) external.push(req.url())});
    await page.goto(base+'/');
    await page.getByRole('heading',{name:'Between you and yours.'}).waitFor();
    assert.equal(await page.locator('main').count(), 1);
    assert(await page.locator('.masthead nav a').evaluateAll(els=>els.every(el=>{const r=el.getBoundingClientRect();return r.width>=44&&r.height>=44})));
    const image = page.getByRole('img',{name:recordRoom.alt});
    await image.evaluate(async (el:HTMLImageElement)=>{await el.decode()});
    const framing = await image.evaluate((el:HTMLImageElement)=>{
      const rect=el.getBoundingClientRect(),style=getComputedStyle(el);
      return {src:new URL(el.currentSrc).pathname,ratio:rect.width/rect.height,naturalRatio:el.naturalWidth/el.naturalHeight,objectFit:style.objectFit,width:Math.round(rect.width),height:Math.round(rect.height),fullyInViewport:rect.left>=0&&rect.right<=innerWidth+1&&rect.top>=0&&rect.bottom<=innerHeight+1,transform:style.transform,objectPosition:style.objectPosition,atSceneEdge:rect.left===0&&rect.top===0&&Math.abs(rect.width-innerWidth)<1,border:style.borderTopWidth};
    });
    assert.equal(framing.src,viewport.width===1440?'/media/record-room-1536.webp':'/media/record-room-900.webp');
    assert(Math.abs(framing.ratio-(viewport.width===1440?1.6:1.5))<.015);assert(Math.abs(framing.naturalRatio-1.5)<.01);
    assert.equal(framing.objectFit,viewport.width===1440?'cover':'contain');assert.equal(framing.objectPosition,'50% 50%');assert.equal(framing.transform,'none');assert(framing.fullyInViewport);assert(framing.atSceneEdge);assert.equal(framing.border,'0px');
    const chosen = delivery.derivatives.find((asset:{url:string})=>asset.url===framing.src);
    const bytes = await page.request.get(base+framing.src);
    assert.equal(bytes.status(),200);assert.match(bytes.headers()['content-type'],/image\/webp/);
    assert.equal(createHash('sha256').update(await bytes.body()).digest('hex'),chosen.sha256);
    const ctaInViewport = await page.getByRole('link',{name:'Connect with Cypher'}).evaluate(el=>el.getBoundingClientRect().bottom<=innerHeight+1);
    assert(ctaInViewport,`Primary install action should remain within first viewport ${viewport.width}x${viewport.height}`);
    assert.equal((await page.request.get(base+'/media/Cypher-02-Record-Room.png')).status(),404);
    await page.screenshot({path:`${evidence}/home-${viewport.width}.png`,fullPage:true,scale:'css'});
    await page.screenshot({path:`${evidence}/opening-viewport-${viewport.width}.png`,scale:'css'});
    const openingStyle = await page.evaluate(()=>({navigationBackground:getComputedStyle(document.querySelector('.masthead')!).backgroundColor,navigationPosition:getComputedStyle(document.querySelector('.masthead')!).position,invitationBackground:getComputedStyle(document.querySelector('.entrance-invitation .threshold-link')!).backgroundColor,framedPhoto:!!document.querySelector('.room-picture,.scene-aperture,.room-spine')}));
    assert.deepEqual(openingStyle,{navigationBackground:'rgba(0, 0, 0, 0)',navigationPosition:'absolute',invitationBackground:'rgba(0, 0, 0, 0)',framedPhoto:false});
    const connectionStudy=await verifyConnectionStudy(page,String(viewport.width));
    await page.getByRole('link',{name:'Connect with Cypher'}).click();
    await page.waitForURL(base+'/install/');
    await page.getByRole('heading',{name:'Get started with Cypher.'}).waitFor();
    // Verify a fresh direct install arrival, not only the path from the environment.
    await page.goto(base+'/install/');
    await page.getByRole('heading',{name:'Get started with Cypher.'}).waitFor();
    await page.screenshot({path:`${evidence}/install-viewport-${viewport.width}.png`,scale:'css'});
    await page.screenshot({path:`${evidence}/install-${viewport.width}.png`,fullPage:true,scale:'css'});
    assert.equal(await page.getByRole('link',{name:'Implementation archive'}).getAttribute('href'),archive);
    assert.equal(await page.getByRole('heading',{name:`Implementation ${release.version}`}).count(),1);
    assert.equal(await page.locator('code.digest').textContent(),release.digest);
    assert(await page.getByText('Independent cross-server messaging verification is pending.',{exact:false}).isVisible());
    assert.equal(await page.getByRole('link',{name:'Release manifest (JSON)'}).getAttribute('href'),distributionPath);
    await page.getByRole('button',{name:'Copy agent brief'}).click();
    await page.getByRole('status').getByText('Agent brief copied.').waitFor();
    assert.equal(await page.evaluate(()=>navigator.clipboard.readText()),agentBrief);
    await auditRoute(page,'/install/',viewport.width,'agent brief copied');
    await page.getByRole('button',{name:'Copy digest'}).click();
    await page.getByRole('status').getByText('SHA-256 copied.').waitFor();
    assert.equal(await page.evaluate(()=>navigator.clipboard.readText()),release.digest);
    await auditRoute(page,'/install/',viewport.width,'checksum copied');
    for (const [route, heading] of routes) {
      await page.goto(base+route);
      await page.getByRole('heading',{name:heading}).waitFor();
      await auditRoute(page,route,viewport.width,'default');
      if (viewport.width===390) semanticParity.set(route,await semanticContent(page));
      assert.equal(await page.locator('a[aria-current=page]').count(),1);
      assert.equal(await page.locator('.footer-copyright').textContent(),'© 2026 Rock Dog Studios');
      assert.equal(await page.getByRole('link',{name:'Terms & licensing',exact:true}).getAttribute('href'),'/terms/');
      assert.equal(await page.getByRole('link',{name:'Source repository'}).getAttribute('href'),release.repo);
      assert(await page.locator('.footer-links a').evaluateAll(els=>els.every(el=>{const r=el.getBoundingClientRect();return r.width>=44&&r.height>=44})));
      if(route==='/terms/'){
        assert.equal(await page.getByRole('link',{name:'Project source and licensing information'}).getAttribute('href'),release.repo);
        assert.equal(await page.getByRole('link',{name:`Source for ${release.version}`}).getAttribute('href'),`${release.repo}/tree/${release.revision}`);
        assert.equal(await page.getByRole('link',{name:'Archive with third-party notices'}).getAttribute('href'),archive);
        assert(await page.locator('main').getByText('No project-wide open-source license has been declared',{exact:false}).isVisible());
      }
      if (route==='/protocol/'||route==='/privacy/'||route==='/terms/') await page.screenshot({path:`${evidence}/${route.slice(1,-1)}-${viewport.width}.png`,fullPage:true,scale:'css'});
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`${viewport.width} overflow at ${route}`);
      await page.keyboard.press('Tab');
      assert.equal(await page.evaluate(()=>document.activeElement?.textContent?.trim()),'Skip to content');
    }
    assert.deepEqual(errors,[]); assert.deepEqual(external,[]);
    const json = await page.request.get(base+contractPath);
    assert.equal(json.status(),200); assert.equal(await json.text(),await readFile(resolve(import.meta.dirname,'../../../transport/install-v1.json'),'utf8'));
    checks.push({viewport,deviceScaleFactor:2,recordRoom:{...framing,bytes:chosen.bytes,sha256:chosen.sha256,ctaInViewport,originalServed:false,...openingStyle},home:'pass',connectionStudy,install:'pass',protocol:'pass',privacy:'pass',terms:'pass',clipboard:'pass',keyboardSkip:'pass',overflow:'none',contract:'exact bytes',externalRequests:external,consoleErrors:errors});
    await context.close();
  }
  const narrow=await browser.newPage({viewport:{width:320,height:800},reducedMotion:'reduce'});
  for(const [route,heading] of routes) {
    await narrow.goto(base+route); await narrow.getByRole('heading',{name:heading}).waitFor();
    assert(await narrow.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`320px overflow at ${route}`);
  }
  await narrow.close();
  // The HTTP body itself contains the complete app. A no-script browser must see the same semantic document.
  const discovery = {routes:[] as unknown[],navigation:'',llms:'',contract:'',sitemap:'',hydration:''};
  const fallback=await browser.newContext({viewport:{width:390,height:844},javaScriptEnabled:false});
  const fallbackPage=await fallback.newPage();
  for(const [route,heading] of routes){
    const response=await fallbackPage.goto(base+route);assert.equal(response?.status(),200);
    const html=await response!.text();assert.match(html,/<div id="app"><!--\[-->/);
    assert.equal((html.match(/<main\b/g)||[]).length,1);
    assert(html.includes('href="/llms.txt"'));assert(html.includes('href="/install/v1.json"'));
    await fallbackPage.getByRole('heading',{name:heading,exact:true}).waitFor({state:'visible'});
    assert.equal(await fallbackPage.locator('#app main').count(),1);
    assert.equal(await fallbackPage.locator('.footer-copyright').textContent(),'© 2026 Rock Dog Studios');
    assert.equal(await fallbackPage.getByRole('link',{name:'Terms & licensing',exact:true}).getAttribute('href'),'/terms/');
    assert.equal(await fallbackPage.locator('noscript main').count(),0);
    assert.equal(await fallbackPage.locator('link[rel=stylesheet]').count(),1);
    assert.equal(await fallbackPage.locator('link[rel=canonical]').getAttribute('href'),`https://cypher.contact${route}`);
    assert.deepEqual(await semanticContent(fallbackPage),semanticParity.get(route),`Static/hydrated content differs on ${route}`);
    if(route==='/install/'){
      assert.equal(await fallbackPage.getByRole('button',{name:'Copy agent brief'}).isVisible(),false);
      assert.equal(await fallbackPage.locator('blockquote.agent-brief').innerText(),agentBrief);
      assert.equal(await fallbackPage.getByRole('link',{name:'Implementation archive'}).getAttribute('href'),archive);
    }
    if(route==='/'){
      await verifyConnectionStudy(fallbackPage,'no-js-390');
      const image=fallbackPage.locator('img.record-room-image');await image.evaluate((el:HTMLImageElement)=>el.decode());
      assert.equal(await image.evaluate((el:HTMLImageElement)=>getComputedStyle(el).objectFit),'contain');
    }
    await auditRoute(fallbackPage,route,390,'JavaScript disabled');
    await fallbackPage.screenshot({path:`${evidence}/no-js-${route==='/'?'home':route.slice(1,-1)}-390.png`,fullPage:true,scale:'css'});
    discovery.routes.push({route,http:200,htmlBytes:Buffer.byteLength(html),semanticParity:'exact',noJavaScript:'pass',title:await fallbackPage.title()});
  }
  const llms=await fallbackPage.request.get(base+'/llms.txt');assert.equal(llms.status(),200);assert.match(llms.headers()['content-type'],/text\/plain/);
  const text=await llms.text();assert.equal(text,await readFile(resolve(import.meta.dirname,'../public/llms.txt'),'utf8'));
  for(const href of ['https://cypher.contact/','https://cypher.contact/install/v1.json',archive,'https://cypher.contact/protocol/','https://cypher.contact/privacy/','https://cypher.contact/terms/'])assert(text.includes(href),href);
  assert(!forbidden.test(text));assert(!productDownloadFraming.test(text));assert(/personal messaging protocol and manager/i.test(text));discovery.llms='200 text/plain; canonical links and immutable package verified';
  const contract=await fallbackPage.request.get(base+contractPath);assert.equal(contract.status(),200);assert.equal(await contract.text(),await readFile(resolve(import.meta.dirname,'../../../transport/install-v1.json'),'utf8'));discovery.contract='200 exact bytes';
  const manifestResp=await fallbackPage.request.get(base+distributionPath);assert.equal(manifestResp.status(),200);const manifest=await manifestResp.json();assert.equal(manifest.release,release.version);assert.equal(manifest.sha256,release.digest);assert.equal(manifest.source_revision,release.revision);assert.equal(manifest.installation_contract_sha256,release.contractDigest);assert.equal(manifest.verification.independent_cross_server_messaging,'pending');
  const tar=await fallbackPage.request.get(base+archive);assert.equal(tar.status(),200);const tarBytes=await tar.body();assert.equal(tarBytes.length,release.bytes);assert.equal(createHash('sha256').update(tarBytes).digest('hex'),release.digest);
  assert.equal(manifest.offline_admin.archive, offlineArchive);
  const companion = await fallbackPage.request.get(base+offlineArchive);
  assert.equal(companion.status(), 200);
  assert.equal(createHash('sha256').update(await companion.body()).digest('hex'), offlineAdmin.digest);
  const sums=await fallbackPage.request.get(base+checksum);assert.equal(sums.status(),200);assert.equal(await sums.text(),`${release.digest}  ${archive.split('/').at(-1)}\n${offlineAdmin.digest}  ${offlineAdmin.name}\n`);
  for(const path of ['/install/README.md','/install/RECOVERY.md']){const resp=await fallbackPage.request.get(base+path);assert.equal(resp.status(),200);const guide=await resp.text();assert(!guide.includes('## Build/review boundary'));}
  Object.assign(discovery,{distribution:'exact beta archive, checksum, manifest and guides; external cross-server pending'});
  for(const path of ['/robots.txt','/sitemap.xml']){const response=await fallbackPage.request.get(base+path);assert.equal(response.status(),200);assert.equal(await response.text(),await readFile(resolve(import.meta.dirname,'../public'+path),'utf8'));}const sitemap=await fallbackPage.request.get(base+'/sitemap.xml'); const sitemapText=await sitemap.text(); for(const [route] of routes)assert(sitemapText.includes(`<loc>https://cypher.contact${route}</loc>`),route); discovery.sitemap='robots and sitemap 200; all five canonical routes listed';
  await fallbackPage.goto(base+'/');
  await fallbackPage.getByRole('link',{name:'Connect with Cypher',exact:true}).click();
  await fallbackPage.waitForURL(base+'/install/');
  await fallbackPage.getByRole('heading',{name:'Get started with Cypher.'}).waitFor();
  await fallbackPage.goto(base+'/');
  await fallbackPage.getByRole('link',{name:'Terms & licensing',exact:true}).click();
  await fallbackPage.waitForURL(base+'/terms/');
  await fallbackPage.getByRole('heading',{name:'Terms & licensing.'}).waitFor();
  discovery.navigation='JavaScript-disabled connection invitation to unchanged install route and footer to terms passed';
  await fallback.close();
  // Pause the browser module: prove the already-visible static DOM is adopted, not recreated.
  const hydration=await browser.newContext({viewport:{width:1440,height:900},permissions:['clipboard-read','clipboard-write']});
  const hydrationPage=await hydration.newPage();let releaseModule!:()=>void;
  const gate=new Promise<void>(resolve=>{releaseModule=resolve});
  await hydrationPage.route('**/assets/*.js',async route=>{await gate;await route.continue()});
  try{
    await hydrationPage.goto(base+'/install/',{waitUntil:'commit'});
    await hydrationPage.getByRole('heading',{name:'Get started with Cypher.'}).waitFor();
    await hydrationPage.evaluate(()=>{(window as any).__cypherStaticMain=document.querySelector('#app main');});
    releaseModule();await hydrationPage.waitForLoadState('load');
    await hydrationPage.getByRole('button',{name:'Copy agent brief'}).click();
    await hydrationPage.getByRole('status').getByText('Agent brief copied.').waitFor();
    assert(await hydrationPage.evaluate(()=>document.querySelector('#app main')===(window as any).__cypherStaticMain));
    discovery.hydration='same static main node; Ripple clipboard interaction passed';
  }finally{releaseModule();await hydration.close()}
  await writeFile(`${evidence}/agent-discovery-check.json`,JSON.stringify({base,...discovery},null,2)+'\n');
  // Exercise the existing human-readable clipboard denial message without any actual clipboard read.
  const denied=await browser.newContext({viewport:{width:390,height:844},reducedMotion:'reduce'});
  await denied.addInitScript(()=>{Object.defineProperty(navigator,'clipboard',{value:{writeText:()=>Promise.reject(new Error('unavailable'))}})});
  const deniedPage=await denied.newPage();await deniedPage.goto(base+'/install/');
  await deniedPage.getByRole('button',{name:'Copy agent brief'}).click();
  await deniedPage.getByRole('status').getByText('Clipboard unavailable. Select and copy the text instead.').waitFor();
  await auditRoute(deniedPage,'/install/',390,'clipboard unavailable');await denied.close();
  await writeFile(`${evidence}/public-copy-check.json`,JSON.stringify({base,surfaces:publicCopy,internalCopyMatches:0,productDownloadFramingMatches:0},null,2)+'\n');
  await writeFile(`${evidence}/browser-check.json`,JSON.stringify({checks,narrow320:'all five routes no horizontal overflow'},null,2)+'\n');
  console.log(JSON.stringify({checks},null,2));
} finally { await browser?.close(); server?.stop(true); }
