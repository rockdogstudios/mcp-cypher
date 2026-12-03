import { mkdir, copyFile, readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { createHash } from 'node:crypto';
import { release, archive, checksum, distributionPath, contractPath } from '../src/release';
import { verifyMedia } from './verify-media';

verifyMedia();
const root = resolve(import.meta.dirname, '../../..');
const contract = resolve(root,'transport/install-v1.json');
const bytes = await readFile(contract);
const body = JSON.parse(bytes.toString('utf8'));
const sha = (data: Uint8Array) => createHash('sha256').update(data).digest('hex');
if (body.version!==1 || body.release!==release.version || sha(bytes)!==release.contractDigest) throw new Error('Wrong installation contract');
const artifact = resolve(root,release.archive);
const artifactBytes = await readFile(artifact);
if (artifactBytes.length!==release.bytes || sha(artifactBytes)!==release.digest) throw new Error('Release digest mismatch');
const output = resolve(import.meta.dirname,'../public');
await mkdir(resolve(output,'install'),{recursive:true}); await mkdir(resolve(output,'releases'),{recursive:true});
await copyFile(contract,resolve(output,'.'+contractPath));
await copyFile(artifact,resolve(output,'.'+archive));
await writeFile(resolve(output,'.'+checksum),`${release.digest}  ${archive.split('/').at(-1)}\n`);
// The source and bundled technical guide remain exact. The web copy omits only the build/review section.
const guide=await readFile(resolve(root,'protocol/v1/standalone.md'),'utf8');
const cleanGuide=guide.replace(/\n## Build\/review boundary\n[\s\S]*?(?=\n## Server prerequisite\n)/,'\n');
if (cleanGuide===guide || !cleanGuide.includes('## Server prerequisite')) throw new Error('Guide cleanup did not match exact section');
await writeFile(resolve(output,'install/README.md'),cleanGuide);
await copyFile(resolve(root,'protocol/v1/RECOVERY.md'),resolve(output,'install/RECOVERY.md'));
const manifest={release:release.version,status:'beta',source_revision:release.revision,archive,sha256:release.digest,bytes:release.bytes,checksum,installation_contract:contractPath,installation_contract_sha256:release.contractDigest,guide:'/install/README.md',recovery:'/install/RECOVERY.md',verification:{isolated_native_and_synthetic_owner_authorization:'passed',independent_cross_server_messaging:'pending'}};
await writeFile(resolve(output,'.'+distributionPath),JSON.stringify(manifest,null,2)+'\n');
