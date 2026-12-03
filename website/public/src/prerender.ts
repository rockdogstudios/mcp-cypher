import { prerender } from 'ripple/server';
import { readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { pageForPath } from './Site.tsrx';

// Build-time only: no listening socket, external service or server bundle in dist.
const dist = resolve(import.meta.dirname, '../dist');
const routes = ['/', '/install/', '/protocol/', '/privacy/', '/terms/'] as const;
for (const route of routes) {
  const { body, head, css, topLevelError } = await prerender(pageForPath(route));
  if (topLevelError) throw topLevelError;
  if (!body || !body.includes('id="content"') || (body.match(/<main\b/g) || []).length !== 1) throw new Error(`Incomplete static HTML for ${route}`);
  const path = resolve(dist, '.' + route, 'index.html');
  const template = await readFile(path, 'utf8');
  const placeholder = '<div id="app"></div>';
  if (!template.includes(placeholder)) throw new Error(`Missing app placeholder for ${route}`);
  const extraHead = head + (css ? `<style data-ripple-ssr>${css}</style>` : '');
  const html = template.replace(placeholder, () => `<div id="app">${body}</div>`).replace('</head>', () => `${extraHead}</head>`);
  await writeFile(path, html);
  console.log(`Prerendered ${route}: ${Buffer.byteLength(body)} bytes of semantic route HTML`);
}
