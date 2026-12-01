import assert from 'node:assert/strict';
import { test } from 'node:test';

import { safeUrl } from './markdown-urls.ts';

test('keeps absolute http and https URLs', () => {
  assert.equal(safeUrl('https://example.com/a?b=c'), 'https://example.com/a?b=c');
  assert.equal(safeUrl(' http://example.com '), 'http://example.com/');
});

test('drops other schemes, relative and malformed URLs', () => {
  for (const url of [
    'javascript:alert(1)',
    'JAVASCRIPT:alert(1)',
    'data:image/png;base64,AAAA',
    'file:///etc/passwd',
    'mailto:someone@example.com',
    '/api/vm/info',
    '//example.com/x',
    'not a url',
    '',
    undefined,
    null
  ]) {
    assert.equal(safeUrl(url), '', String(url));
  }
});
