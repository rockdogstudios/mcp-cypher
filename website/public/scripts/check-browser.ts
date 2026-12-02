import { chromium } from 'playwright';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { strict as assert } from 'node:assert';
import { release, archive, contractPath } from '../src/release';

const root = resolve(import.meta.dirname, '../dist');
const evidence = resolve(import.meta.dirname, '../evidence');
await mkdir(evidence, { recursive: true });
const knownPages = new Set(['/', '/install/', '/protocol/', '/privacy/']);
const server = Bun.serve({hostname:'127.0.0.1',port:0,fetch(req){
  const path = new URL(req.url).pathname;
  if (knownPages.has(path)) return new Response(Bun.file(`${root}${path}index.html`));
  if (path === contractPath || /^\/assets\/[\w.-]+\.(css|js)$/.test(path)) return new Response(Bun.file(`${root}${path}`));
  return new Response('Not found', {status:404});
}});
const base = `http://127.0.0.1:${server.port}`;
let browser;
try {
  browser = await chromium.launch({headless:true, executablePath:process.env.CYPHER_BROWSER_EXECUTABLE || undefined});
  const checks = [];
  for (const viewport of [{width:1440,height:900},{width:390,height:844}]) {
    const context = await browser.newContext({viewport,reducedMotion:'reduce',permissions:['clipboard-read','clipboard-write']});
    const page = await context.newPage();
    const errors:string[] = [];
    const external:string[]=[];
    page.on('pageerror', (err) => errors.push(err.message));
    page.on('request', req => {if (!req.url().startsWith(base)) external.push(req.url())});
    await page.goto(base+'/');
    await page.getByRole('heading',{name:'Between you and yours.'}).waitFor();
    assert.equal(await page.locator('main').count(), 1);
    await page.screenshot({path:`${evidence}/home-${viewport.width}.png`,fullPage:true});
    await page.getByRole('link',{name:'Get Cypher'}).click();
    await page.waitForURL(base+'/install/');
    await page.getByRole('heading',{name:'Make it yours.'}).waitFor();
    assert.equal(await page.getByRole('link',{name:'Download archive'}).getAttribute('href'),archive);
    assert.equal(await page.locator('code.digest').textContent(),release.digest);
    await page.getByRole('button',{name:'Copy agent brief'}).click();
    await page.getByRole('status').getByText('Agent brief copied.').waitFor();
    assert.match(await page.evaluate(()=>navigator.clipboard.readText()),/installation plan for my approval/);
    await page.screenshot({path:`${evidence}/install-${viewport.width}.png`,fullPage:true});
    for (const [route, heading] of [['/protocol/','Two ends. One connection.'],['/privacy/','Yours stays yours.'],['/','Between you and yours.'],['/install/','Make it yours.']]) {
      await page.goto(base+route);
      await page.getByRole('heading',{name:heading}).waitFor();
      assert.equal(await page.locator('nav [aria-current=page]').count(),1);
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`${viewport.width} overflow at ${route}`);
      await page.keyboard.press('Tab');
      assert.equal(await page.evaluate(()=>document.activeElement?.textContent?.trim()),'Skip to content');
    }
    assert.deepEqual(errors,[]); assert.deepEqual(external,[]);
    const json = await page.request.get(base+contractPath);
    assert.equal(json.status(),200); assert.equal(await json.text(),await readFile(resolve(import.meta.dirname,'../../../transport/install-v1.json'),'utf8'));
    checks.push({viewport,home:'pass',install:'pass',protocol:'pass',privacy:'pass',clipboard:'pass',keyboardSkip:'pass',overflow:'none',contract:'exact bytes',externalRequests:external,consoleErrors:errors});
    await context.close();
  }
  await writeFile(`${evidence}/browser-check.json`,JSON.stringify({checks},null,2)+'\n');
  console.log(JSON.stringify({checks},null,2));
} finally { await browser?.close(); server.stop(true); }
