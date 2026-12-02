import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const src = join(dirname(fileURLToPath(import.meta.url)), '..');

const calls = readdirSync(src, { recursive: true, encoding: 'utf8' })
  .filter((file) => /\.tsx?$/.test(file) && !file.endsWith('.test.ts'))
  .flatMap((file) => {
    const text = readFileSync(join(src, file), 'utf8');
    return [
      ...text.matchAll(/\bhttp\s*\.(?:get|post|delete)(?:<[^()]*>)?\(\s*['"`](\/[^'"`]*)/g)
    ].map((match) => `${file}: ${match[1]}`);
  });

// The server has no route outside /api: such a request gets the page itself,
// or a 404, and whatever it was for fails without a word.
test('every request of the http client names a path under /api', () => {
  assert.ok(calls.length > 100, `only ${calls.length} calls found`);
  assert.deepEqual(
    calls.filter((call) => !call.includes(': /api/')),
    []
  );
});
