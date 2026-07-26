import assert from 'node:assert/strict';
import test from 'node:test';

import { normalizeBaseUrl } from './generate-release-notes.mjs';

test('normalizeBaseUrl removes all trailing slashes without changing the host', () => {
  assert.equal(normalizeBaseUrl(' https://forgejo.example.test/// '), 'https://forgejo.example.test');
});

test('normalizeBaseUrl preserves the default host and empty slash-only input behavior', () => {
  assert.equal(normalizeBaseUrl(), 'https://github.com');
  assert.equal(normalizeBaseUrl('////'), '');
});
