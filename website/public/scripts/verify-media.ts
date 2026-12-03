import { existsSync, readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { resolve } from 'node:path';
import { strict as assert } from 'node:assert';
import { recordRoom } from '../src/media';

const root = resolve(import.meta.dirname, '../../..');
const approvedSHA = '6291e1b5f62a926cf30e9d5237df638357eb49f04c7b7b29ebb8f9f178eb407b';
const digest = (buffer: Buffer) => createHash('sha256').update(buffer).digest('hex');
function pngSize(buffer: Buffer) {
  assert.equal(buffer.subarray(0,8).toString('hex'),'89504e470d0a1a0a');
  assert.equal(buffer.toString('ascii',12,16),'IHDR');
  return [buffer.readUInt32BE(16),buffer.readUInt32BE(20)];
}
function webpSize(buffer: Buffer) {
  assert.equal(buffer.toString('ascii',0,4),'RIFF');
  assert.equal(buffer.toString('ascii',8,12),'WEBP');
  // The committed cwebp encodes are simple lossy VP8 bitstreams.
  assert.equal(buffer.toString('ascii',12,16),'VP8 ');
  assert.equal(buffer.subarray(23,26).toString('hex'),'9d012a');
  return [buffer.readUInt16LE(26)&0x3fff, buffer.readUInt16LE(28)&0x3fff];
}
export function verifyMedia() {
  const manifest = JSON.parse(readFileSync(resolve(root,'website/editorial/opening-time/delivery.json'),'utf8'));
  const scene = JSON.parse(readFileSync(resolve(root,'website/editorial/opening-time/scene.json'),'utf8'));
  const master = manifest.master;
  assert.equal(master.path,'website/editorial/opening-time/masters/Cypher-02-Record-Room.png');
  assert.equal(master.sha256,approvedSHA);
  assert.equal(master.bytes,2_588_384);
  const masterPath=resolve(root,master.path);
  const originalVerified=existsSync(masterPath);
  if (originalVerified) {
    const original=readFileSync(masterPath);
    assert.equal(digest(original),approvedSHA);
    assert.deepEqual(pngSize(original),[1536,1024]);
    assert.equal(original.length,master.bytes);
  } else {
    assert(!process.env.CYPHER_REQUIRE_MASTER,'Exact local master required for this review');
    console.log('Local original not present in public checkout; verifying pinned derivative bytes.');
  }
  assert.deepEqual([master.width,master.height],[1536,1024]);
  assert.equal(scene.master.sha256,approvedSHA);
  assert.equal(scene.master.dsd_operator_registration,null);
  assert.equal(manifest.approval.external_media_spend_usd,0);
  assert.equal(manifest.approval.operator_registration,'not_registered_or_verified');
  assert.deepEqual(manifest.derivatives.map((entry: {width:number})=>entry.width),[600,900,1536]);
  for (const asset of manifest.derivatives) {
    assert.equal(asset.url,`/media/record-room-${asset.width}.webp`);
    assert.equal(asset.path,`website/public/public${asset.url}`);
    assert.equal(asset.width*2,asset.height*3);
    const data=readFileSync(resolve(root,asset.path));
    assert.equal(data.length,asset.bytes);
    assert.equal(digest(data),asset.sha256);
    assert.deepEqual(webpSize(data),[asset.width,asset.height]);
    assert(data.length<=(asset.width===1536?220_000:100_000),'Media byte budget');
  }
  assert.equal(recordRoom.srcset,manifest.derivatives.map((a:{url:string,width:number})=>`${a.url} ${a.width}w`).join(', '));
  assert.equal(recordRoom.src,manifest.derivatives.at(-1).url);
  return {source:approvedSHA,originalVerified,derivatives:manifest.derivatives.map((a:{url:string,bytes:number})=>({url:a.url,bytes:a.bytes}))};
}
if (import.meta.main) console.log(JSON.stringify(verifyMedia(),null,2));
