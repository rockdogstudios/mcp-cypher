import { mkdir, copyFile, readFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { createHash } from 'node:crypto';
import { release } from '../src/release';
import { verifyMedia } from './verify-media';

verifyMedia();

const root = resolve(import.meta.dirname, '../../..');
const contract = resolve(root, 'transport/install-v1.json');
const body = JSON.parse(await readFile(contract, 'utf8'));
if (body.version !== 1 || body.release !== release.version) throw new Error('Wrong installation contract');
const digest = createHash('sha256').update(await readFile(resolve(root, release.archive))).digest('hex');
if (digest !== release.digest) throw new Error('Archive digest mismatch');
const output = resolve(import.meta.dirname, '../public/install');
await mkdir(output, { recursive: true });
await copyFile(contract, resolve(output, 'v1.json'));
