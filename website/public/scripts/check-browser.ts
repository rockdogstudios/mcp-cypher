import { chromium } from 'playwright';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { strict as assert } from 'node:assert';
import { release, archive, contractPath, agentBrief } from '../src/release';
import { recordRoom } from '../src/media';
import { createHash } from 'node:crypto';

const root = resolve(import.meta.dirname, '../dist');
const evidence = process.env.CYPHER_BROWSER_EVIDENCE ? resolve(process.env.CYPHER_BROWSER_EVIDENCE) : resolve(import.meta.dirname, '../evidence');
await mkdir(evidence, { recursive: true });
const knownPages = new Set(['/', '/install/', '/protocol/', '/privacy/']);
const delivery = JSON.parse(await readFile(resolve(import.meta.dirname,'../../editorial/opening-time/delivery.json'),'utf8'));
const mediaPaths = new Set<string>(delivery.derivatives.map((asset:{url:string})=>asset.url));
const reviewBase = process.env.CYPHER_BROWSER_BASE;
if (reviewBase && !/^http:\/\/127\.0\.0\.1:\d+$/.test(reviewBase)) throw new Error('Browser review must be an explicit loopback URL');
const server = reviewBase ? undefined : Bun.serve({hostname:'127.0.0.1',port:0,fetch(req){
  const path = new URL(req.url).pathname;
  if (knownPages.has(path)) return new Response(Bun.file(`${root}${path}index.html`));
  if (path === contractPath || mediaPaths.has(path) || /^\/assets\/[\w.-]+\.(css|js)$/.test(path)) return new Response(Bun.file(`${root}${path}`));
  return new Response('Not found', {status:404});
}});
const base = reviewBase || `http://127.0.0.1:${server!.port}`;
let browser;
try {
  browser = await chromium.launch({headless:true, executablePath:process.env.CYPHER_BROWSER_EXECUTABLE || undefined});
  const checks = [];
  const publicCopy = [];
  const forbidden = /\b(?:brindle|dsd operator|placeholder|lorem ipsum|owner-approved installation|verified standalone linux candidate|pre-release candidate|review verification evidence|staging only|internal project|editorial review)\b|\/REVIEW\.md/i;
  const routes = [['/','Between you and yours.'],['/install/','Install Cypher.'],['/protocol/','Two ends. One connection.'],['/privacy/','Yours stays yours.']];
  async function auditRoute(page: any, route: string, width: number, state: string) {
    const copy = await page.evaluate(()=>({title:document.title,description:document.querySelector('meta[name=description]')?.getAttribute('content')||'',text:document.body.innerText,accessible:Array.from(document.querySelectorAll('[aria-label],img[alt]'),el=>el.getAttribute('aria-label')||el.getAttribute('alt')||''),links:Array.from(document.querySelectorAll('a[href]'),el=>el.getAttribute('href')||''),noscript:document.querySelector('noscript')?.textContent||''}));
    assert(!forbidden.test(JSON.stringify(copy)),`Internal copy at ${route} ${state}`);
    assert(copy.title && copy.description && copy.text.trim(),`Missing public copy ${route} ${state}`);
    publicCopy.push({route,width,state,...copy});
  }
  for (const viewport of [{width:1440,height:900},{width:390,height:844}]) {
    const context = await browser.newContext({viewport,deviceScaleFactor:2,reducedMotion:'reduce',permissions:['clipboard-read','clipboard-write']});
    const page = await context.newPage();
    const errors:string[] = [];
    const external:string[]=[];
    page.on('pageerror', (err) => errors.push(err.message));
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
    const ctaInViewport = await page.getByRole('link',{name:'Install Cypher'}).evaluate(el=>el.getBoundingClientRect().bottom<=innerHeight+1);
    assert(ctaInViewport,`Primary install action should remain within first viewport ${viewport.width}x${viewport.height}`);
    assert.equal((await page.request.get(base+'/media/Cypher-02-Record-Room.png')).status(),404);
    await page.screenshot({path:`${evidence}/home-${viewport.width}.png`,fullPage:true,scale:'css'});
    await page.screenshot({path:`${evidence}/opening-viewport-${viewport.width}.png`,scale:'css'});
    const openingStyle = await page.evaluate(()=>({navigationBackground:getComputedStyle(document.querySelector('.masthead')!).backgroundColor,navigationPosition:getComputedStyle(document.querySelector('.masthead')!).position,invitationBackground:getComputedStyle(document.querySelector('.entrance-invitation .threshold-link')!).backgroundColor,framedPhoto:!!document.querySelector('.room-picture,.scene-aperture,.room-spine')}));
    assert.deepEqual(openingStyle,{navigationBackground:'rgba(0, 0, 0, 0)',navigationPosition:'absolute',invitationBackground:'rgba(0, 0, 0, 0)',framedPhoto:false});
    await page.getByRole('link',{name:'Install Cypher'}).click();
    await page.waitForURL(base+'/install/');
    await page.getByRole('heading',{name:'Install Cypher.'}).waitFor();
    // Verify a fresh direct install arrival, not only the path from the environment.
    await page.goto(base+'/install/');
    await page.getByRole('heading',{name:'Install Cypher.'}).waitFor();
    await page.screenshot({path:`${evidence}/install-viewport-${viewport.width}.png`,scale:'css'});
    await page.screenshot({path:`${evidence}/install-${viewport.width}.png`,fullPage:true,scale:'css'});
    assert.equal(await page.getByRole('link',{name:'Download archive'}).getAttribute('href'),archive);
    assert.equal(await page.locator('code.digest').textContent(),release.digest);
    await page.getByRole('button',{name:'Copy agent brief'}).click();
    await page.getByRole('status').getByText('Agent brief copied.').waitFor();
    assert.equal(await page.evaluate(()=>navigator.clipboard.readText()),agentBrief);
    await auditRoute(page,'/install/',viewport.width,'agent brief copied');
    await page.getByRole('button',{name:'Copy digest'}).click();
    await page.getByRole('status').getByText('SHA-256 copied.').waitFor();
    assert.equal(await page.evaluate(()=>navigator.clipboard.readText()),release.digest);
    await auditRoute(page,'/install/',viewport.width,'checksum copied');
    for (const [route, heading] of [['/protocol/','Two ends. One connection.'],['/privacy/','Yours stays yours.'],['/','Between you and yours.'],['/install/','Install Cypher.']]) {
      await page.goto(base+route);
      await page.getByRole('heading',{name:heading}).waitFor();
      await auditRoute(page,route,viewport.width,'default');
      assert.equal(await page.locator('nav [aria-current=page]').count(),1);
      if (route==='/protocol/'||route==='/privacy/') await page.screenshot({path:`${evidence}/${route.slice(1,-1)}-${viewport.width}.png`,fullPage:true,scale:'css'});
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`${viewport.width} overflow at ${route}`);
      await page.keyboard.press('Tab');
      assert.equal(await page.evaluate(()=>document.activeElement?.textContent?.trim()),'Skip to content');
    }
    assert.deepEqual(errors,[]); assert.deepEqual(external,[]);
    const json = await page.request.get(base+contractPath);
    assert.equal(json.status(),200); assert.equal(await json.text(),await readFile(resolve(import.meta.dirname,'../../../transport/install-v1.json'),'utf8'));
    checks.push({viewport,deviceScaleFactor:2,recordRoom:{...framing,bytes:chosen.bytes,sha256:chosen.sha256,ctaInViewport,originalServed:false,...openingStyle},home:'pass',install:'pass',protocol:'pass',privacy:'pass',clipboard:'pass',keyboardSkip:'pass',overflow:'none',contract:'exact bytes',externalRequests:external,consoleErrors:errors});
    await context.close();
  }
  const narrow=await browser.newPage({viewport:{width:320,height:800},reducedMotion:'reduce'});
  for(const [route,heading] of [['/','Between you and yours.'],['/install/','Install Cypher.'],['/protocol/','Two ends. One connection.'],['/privacy/','Yours stays yours.']]) {
    await narrow.goto(base+route); await narrow.getByRole('heading',{name:heading}).waitFor();
    assert(await narrow.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`320px overflow at ${route}`);
  }
  await narrow.close();
  // Verify no-JavaScript fallback text actually renders, not just its source markup.
  const fallback=await browser.newContext({viewport:{width:390,height:844},javaScriptEnabled:false});
  const fallbackPage=await fallback.newPage();
  for(const [route] of routes){
    const response=await fallbackPage.goto(base+route);assert.equal(response?.status(),200);
    await fallbackPage.locator('noscript main').waitFor({state:'visible'});
    await auditRoute(fallbackPage,route,390,'JavaScript disabled');
  }
  await fallback.close();
  // Exercise the existing human-readable clipboard denial message without any actual clipboard read.
  const denied=await browser.newContext({viewport:{width:390,height:844},reducedMotion:'reduce'});
  await denied.addInitScript(()=>{Object.defineProperty(navigator,'clipboard',{value:{writeText:()=>Promise.reject(new Error('unavailable'))}})});
  const deniedPage=await denied.newPage();await deniedPage.goto(base+'/install/');
  await deniedPage.getByRole('button',{name:'Copy agent brief'}).click();
  await deniedPage.getByRole('status').getByText('Clipboard unavailable. Select and copy the text instead.').waitFor();
  await auditRoute(deniedPage,'/install/',390,'clipboard unavailable');await denied.close();
  await writeFile(`${evidence}/public-copy-check.json`,JSON.stringify({base,surfaces:publicCopy,internalCopyMatches:0},null,2)+'\n');
  await writeFile(`${evidence}/browser-check.json`,JSON.stringify({checks,narrow320:'all four routes no horizontal overflow'},null,2)+'\n');
  console.log(JSON.stringify({checks},null,2));
} finally { await browser?.close(); server?.stop(true); }
