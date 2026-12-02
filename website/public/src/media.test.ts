import { expect, test } from 'bun:test';
import { verifyMedia } from '../scripts/verify-media';

test('exact owner-approved master and full-frame responsive derivatives are pinned', () => {
  const evidence = verifyMedia();
  expect(evidence.source).toBe('6291e1b5f62a926cf30e9d5237df638357eb49f04c7b7b29ebb8f9f178eb407b');
  expect(evidence.derivatives).toHaveLength(3);
});
