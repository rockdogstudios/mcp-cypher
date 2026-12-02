import { expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { agentBrief, contractUrl, release } from './release';

const project=resolve(import.meta.dirname,'..');
const forbidden=/\b(?:brindle|dsd operator|placeholder|lorem ipsum|owner-approved installation|verified standalone linux candidate|pre-release candidate|review verification evidence|staging only|internal project|editorial review)\b|\/REVIEW\.md/i;

test('all public copy sources exclude internal/project review language', () => {
  for(const file of ['src/Site.tsrx','src/media.ts','src/release.ts','index.html','install/index.html','protocol/index.html','privacy/index.html','terms/index.html','public/llms.txt']) {
    expect(readFileSync(resolve(project,file),'utf8')).not.toMatch(forbidden);
  }
});

test('the installation prompt uses a public immutable contract and preserves approval', () => {
  expect(contractUrl).toBe(`${release.repo}/raw/${release.revision}/transport/install-v1.json`);
  expect(agentBrief).toContain(contractUrl);
  expect(agentBrief).toContain('verify the archive SHA-256');
  expect(agentBrief).toContain('Do not install or provision anything until I approve.');
});
