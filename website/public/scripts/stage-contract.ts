import { execFileSync } from 'node:child_process';
import { mkdir, copyFile, readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { createHash } from 'node:crypto';
import { release, archive, checksum, distributionPath, contractPath } from '../src/release';
import { verifyMedia } from './verify-media';

verifyMedia();
const root = resolve(import.meta.dirname, '../../..');
const sha = (data: Uint8Array) => createHash('sha256').update(data).digest('hex');

const artifact = resolve(root,release.archive);
const artifactBytes = await readFile(artifact);
if (artifactBytes.length!==release.bytes || sha(artifactBytes)!==release.digest) throw new Error('Release digest mismatch');
const member = (name: string) => execFileSync('tar', ['-xOzf', artifact, name]);
const bytes = member('protocol/v1/install.json');
const body = JSON.parse(bytes.toString('utf8'));
if (body.version!==1 || body.release!==release.version || sha(bytes)!==release.contractDigest) throw new Error('Wrong installation contract');
const output = resolve(import.meta.dirname,'../public');
await mkdir(resolve(output,'install'),{recursive:true}); await mkdir(resolve(output,'releases'),{recursive:true});
await writeFile(resolve(output,'.'+contractPath),bytes);
await copyFile(artifact,resolve(output,'.'+archive));
const sums = await readFile(resolve(artifact, '../SHA256SUMS'), 'utf8');
if (sums !== `${release.digest}  ${archive.split('/').at(-1)}\n`) {
  throw new Error('Release checksums mismatch');
}
await writeFile(resolve(output,'.'+checksum), sums);
const guide=member('README.md').toString('utf8');
if (guide.includes('## Build/review boundary') || !guide.includes('## Server prerequisite')) throw new Error('Invalid public guide');
await writeFile(resolve(output,'install/README.md'),guide);
await writeFile(resolve(output,'install/RECOVERY.md'),member('RECOVERY.md'));
const raw=`https://raw.githubusercontent.com/rockdogstudios/mcp-cypher/refs/tags/${release.tag}`;
const manifest = {
  release: release.version,
  status: 'beta',
  source_revision: release.revision,
  tag: release.tag,
  archive,
  sha256: release.digest,
  bytes: release.bytes,
  checksum,
  installation_contract: contractPath,
  installation_contract_sha256: release.contractDigest,
  repository_archive: `${raw}/${release.archive}`,
  repository_checksum: `${raw}/release/cypher-${release.version}/SHA256SUMS`,
  repository_installation_contract: `${raw}/transport/install-v1.json`,
  guide: '/install/README.md',
  recovery: '/install/RECOVERY.md',
  verification: {
    isolated_native_and_synthetic_owner_authorization: 'passed',
    independent_cross_server_messaging: 'pending',
  },
};
const publishedManifest = await readFile(resolve(artifact,'../release.json'),'utf8');
if (publishedManifest!==JSON.stringify(manifest,null,2)+'\n') throw new Error('Release manifest mismatch');
await writeFile(resolve(output,'.'+distributionPath),publishedManifest);
