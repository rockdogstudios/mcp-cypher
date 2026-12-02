import { test, expect } from 'bun:test';
import { readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { resolve } from 'node:path';
import { release, archive, source, agentBrief, contractPath, contractUrl } from './release';
const root = resolve(import.meta.dirname, '../../..');

test('public release is pinned to the approved candidate and protocol', () => {
  expect(createHash('sha256').update(readFileSync(resolve(root, release.archive))).digest('hex')).toBe(release.digest);
  const contract = JSON.parse(readFileSync(resolve(root,'transport/install-v1.json'),'utf8'));
  expect(contract.release).toBe(release.version);
  expect(contract.version).toBe(1);
  expect(archive).toContain(release.revision);
  expect(source('protocol/v1/README.md')).toContain(release.revision);
  expect(contractPath).toBe('/install/v1.json');
  expect(contractUrl).toContain(release.revision);
  expect(contractUrl).toContain('/transport/install-v1.json');
  expect(agentBrief).toContain(contractUrl);
  expect(agentBrief).toContain('approval');
});
