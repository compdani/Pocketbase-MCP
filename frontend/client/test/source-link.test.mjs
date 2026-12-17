import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { sourceLinkPath } from '../source-link.mjs';

test('SourceLink confines normalized routes to the host prefix', () => {
  const cases = JSON.parse(readFileSync(new URL('./fixtures/source-links.json', import.meta.url), 'utf8'));
  for (const { href, base, expected } of cases) {
    assert.equal(sourceLinkPath(href, base), expected ?? '', href);
  }
  assert.equal(sourceLinkPath(null), '');
  assert.equal(sourceLinkPath(''), '');
});
