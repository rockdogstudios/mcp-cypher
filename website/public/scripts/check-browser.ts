import { chromium } from 'playwright';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { strict as assert } from 'node:assert';
import { release, archive, contractPath } from '../src/release';
import { recordRoom } from '../src/media';
import { createHash } from 'node:crypto';

const root = resolve(import.meta.dirname, '../dist');
const evidence = resolve(import.meta.dirname, '../evidence');
await mkdir(evidence, { recursive: true });
const knownPages = new Set(['/', '/install/', '/protocol/', '/privacy/']);
const delivery = JSON.parse(await readFile(resolve(import.meta.dirname,'../../editorial/opening-time/delivery.json'),'utf8'));
const mediaPaths = new Set<string>(delivery.derivatives.map((asset:{url:string})=>asset.url));
const server = Bun.serve({hostname:'127.0.0.1',port:0,fetch(req){
  const path = new URL(req.url).pathname;
  if (knownPages.has(path)) return new Response(Bun.file(`${root}${path}index.html`));
  if (path === contractPath || mediaPaths.has(path) || /^\/assets\/[\w.-]+\.(css|js)$/.test(path)) return new Response(Bun.file(`${root}${path}`));
  return new Response('Not found', {status:404});
}});
const base = `http://127.0.0.1:${server.port}`;
let browser;
try {
  browser = await chromium.launch({headless:true, executablePath:process.env.CYPHER_BROWSER_EXECUTABLE || undefined});
  const checks = [];
  for (const viewport of [{width:1440,height:900},{width:390,height:844}]) {
    const context = await browser.newContext({viewport,deviceScaleFactor:2,reducedMotion:'reduce',permissions:['clipboard-read','clipboard-write']});
    const page = await context.newPage();
    const errors:string[] = [];
    const external:string[]=[];
    page.on('pageerror', (err) => errors.push(err.message));
    page.on('request', req => {if (!req.url().startsWith(base)) external.push(req.url())});
    await page.goto(base+'/');
    await page.getByRole('heading',{name:'The Record Room.'}).waitFor();
    assert.equal(await page.locator('main').count(), 1);
    const image = page.getByRole('img',{name:recordRoom.alt});
    await image.evaluate(async (el:HTMLImageElement)=>{await el.decode()});
    const framing = await image.evaluate((el:HTMLImageElement)=>{
      const rect=el.getBoundingClientRect(),style=getComputedStyle(el);
      return {src:new URL(el.currentSrc).pathname,ratio:rect.width/rect.height,naturalRatio:el.naturalWidth/el.naturalHeight,objectFit:style.objectFit,width:Math.round(rect.width),height:Math.round(rect.height),fullyInViewport:rect.left>=0&&rect.right<=innerWidth+1&&rect.top>=0&&rect.bottom<=innerHeight+1,transform:style.transform,objectPosition:style.objectPosition};
    });
    assert.equal(framing.src,viewport.width===1440?'/media/record-room-1536.webp':'/media/record-room-900.webp');
    assert(Math.abs(framing.ratio-(viewport.width===1440?1.6:1.5))<.015);assert(Math.abs(framing.naturalRatio-1.5)<.01);
    assert.equal(framing.objectFit,viewport.width===1440?'cover':'contain');assert.equal(framing.objectPosition,'50% 50%');assert.equal(framing.transform,'none');assert(framing.fullyInViewport);
    const chosen = delivery.derivatives.find((asset:{url:string})=>asset.url===framing.src);
    const bytes = await page.request.get(base+framing.src);
    assert.equal(bytes.status(),200);assert.match(bytes.headers()['content-type'],/image\/webp/);
    assert.equal(createHash('sha256').update(await bytes.body()).digest('hex'),chosen.sha256);
    const ctaInViewport = await page.getByRole('link',{name:'Get Cypher'}).evaluate(el=>el.getBoundingClientRect().bottom<=innerHeight+1);
    assert(ctaInViewport,`Primary install action should remain within first viewport ${viewport.width}x${viewport.height}`);
    assert.equal((await page.request.get(base+'/media/Cypher-02-Record-Room.png')).status(),404);
    await page.screenshot({path:`${evidence}/home-${viewport.width}.png`,fullPage:true,scale:'css'});
    await page.screenshot({path:`${evidence}/opening-viewport-${viewport.width}.png`,scale:'css'});
    let frameInteraction = 'phone already shows full 3:2';
    const frameButton=page.getByRole('button',{name:'Full frame'});
    if (viewport.width===1440) {
      await frameButton.focus(); await page.keyboard.press('Enter');
      await page.getByRole('button',{name:'Editorial frame'}).waitFor();
      assert.equal(await page.getByRole('button',{name:'Editorial frame'}).getAttribute('aria-pressed'),'true');
      const full=await image.evaluate((el:HTMLImageElement)=>({ratio:el.clientWidth/el.clientHeight,fit:getComputedStyle(el).objectFit,src:new URL(el.currentSrc).pathname}));
      assert(Math.abs(full.ratio-1.5)<.015);assert.equal(full.fit,'contain');assert.equal(full.src,framing.src);
      await page.screenshot({path:`${evidence}/full-frame-${viewport.width}.png`,fullPage:true,scale:'css'});
      await page.getByRole('button',{name:'Editorial frame'}).click();
      assert.equal(await page.getByRole('button',{name:'Full frame'}).getAttribute('aria-pressed'),'false');
      frameInteraction='keyboard full-frame and return passed; same derivative';
    } else { assert.equal(await frameButton.isVisible(),false); }

    await page.getByRole('link',{name:'Get Cypher'}).click();
    await page.waitForURL(base+'/install/');
    await page.getByRole('heading',{name:'Make it yours.'}).waitFor();
    assert.equal(await page.getByRole('link',{name:'Download archive'}).getAttribute('href'),archive);
    assert.equal(await page.locator('code.digest').textContent(),release.digest);
    await page.getByRole('button',{name:'Copy agent brief'}).click();
    await page.getByRole('status').getByText('Agent brief copied.').waitFor();
    assert.match(await page.evaluate(()=>navigator.clipboard.readText()),/installation plan for my approval/);
    await page.screenshot({path:`${evidence}/install-${viewport.width}.png`,fullPage:true,scale:'css'});
    for (const [route, heading] of [['/protocol/','Two ends. One connection.'],['/privacy/','Yours stays yours.'],['/','The Record Room.'],['/install/','Make it yours.']]) {
      await page.goto(base+route);
      await page.getByRole('heading',{name:heading}).waitFor();
      assert.equal(await page.locator('nav [aria-current=page]').count(),1);
      if (route==='/protocol/'||route==='/privacy/') await page.screenshot({path:`${evidence}/${route.slice(1,-1)}-${viewport.width}.png`,fullPage:true,scale:'css'});
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`${viewport.width} overflow at ${route}`);
      await page.keyboard.press('Tab');
      assert.equal(await page.evaluate(()=>document.activeElement?.textContent?.trim()),'Skip to content');
    }
    assert.deepEqual(errors,[]); assert.deepEqual(external,[]);
    const json = await page.request.get(base+contractPath);
    assert.equal(json.status(),200); assert.equal(await json.text(),await readFile(resolve(import.meta.dirname,'../../../transport/install-v1.json'),'utf8'));
    checks.push({viewport,deviceScaleFactor:2,recordRoom:{...framing,bytes:chosen.bytes,sha256:chosen.sha256,ctaInViewport,originalServed:false,frameInteraction},home:'pass',install:'pass',protocol:'pass',privacy:'pass',clipboard:'pass',keyboardSkip:'pass',overflow:'none',contract:'exact bytes',externalRequests:external,consoleErrors:errors});
    await context.close();
  }
  await writeFile(`${evidence}/browser-check.json`,JSON.stringify({checks},null,2)+'\n');
  console.log(JSON.stringify({checks},null,2));
} finally { await browser?.close(); server.stop(true); }
