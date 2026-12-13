import { expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { agentBrief, contractUrl, distributionUrl, release } from './release';

const project=resolve(import.meta.dirname,'..');
const forbidden=/\b(?:placeholder|lorem ipsum|owner-approved installation|verified standalone linux candidate|pre-release candidate|review verification evidence|staging only|internal project|editorial review)\b|\/REVIEW\.md/i;

test('all public copy sources exclude internal/project review language', () => {
  for(const file of ['src/Site.tsrx','src/Connection.tsrx','src/media.ts','src/release.ts','index.html','install/index.html','protocol/index.html','privacy/index.html','terms/index.html','public/llms.txt']) {
    expect(readFileSync(resolve(project,file),'utf8')).not.toMatch(forbidden);
  }
});

test('the installation prompt uses a public immutable contract and preserves approval', () => {
  expect(contractUrl).toBe('https://cypher.contact/install/v1.json');
  expect(agentBrief).toContain(distributionUrl);
  expect(agentBrief).toContain(contractUrl);
  expect(agentBrief).toContain('Verify the archive SHA-256');
  expect(agentBrief).toContain('Obtain my approval before setup');
});

// Product identity must stay protocol-first; implementation references remain exact.
test('public copy leads with connection rather than a packaged product', () => {
  const files = ['src/Site.tsrx','src/Connection.tsrx','index.html','install/index.html','protocol/index.html','privacy/index.html','terms/index.html','public/llms.txt'];
  const forbiddenProduct = /\b(?:download|install cypher|self-hosted correspondence component|cypher is a pre-release|product overview)\b/i;
  for (const file of files) expect(readFileSync(resolve(project,file),'utf8')).not.toMatch(forbiddenProduct);
  const site=readFileSync(resolve(project,'src/Site.tsrx'),'utf8');
  expect(site).toContain('personal messaging protocol and manager');
  expect(site).toContain('no central inbox or directory');
  expect(site).toContain('Connect with Cypher');
  expect(site).toContain('Get started with');
  expect(site).toContain('Implementation archive');
});

test('connection study is a static example, not an active invitation', () => {
  const study=readFileSync(resolve(project,'src/Connection.tsrx'),'utf8');
  expect(study).toContain("exampleQRText = 'CYPHER EXAMPLE ONLY. NO LIVE INVITATION.'");
  expect(study).toContain('60:00 <span>At creation · single use');
  expect(study).toContain('No live invitation');
  expect(study).toContain('Illustrative screens.');
  expect(study).not.toMatch(/<button\b|<input\b|<form\b|fetch\(|onClick/);
});

test('beta disclosure and real consent are retained',()=>{
  const site=readFileSync(resolve(project,'src/Site.tsrx'),'utf8');
  expect(site).toContain('Independent cross-server messaging verification is pending');
  expect(site).toContain('No project-wide open-source license has been declared');
  expect(agentBrief).toContain('genuine device verification');
  expect(agentBrief).toContain('explicit scope consent');
  expect(agentBrief).toContain('No new spend');
});
