import assert from 'node:assert/strict';
import { test } from 'node:test';

import { keepEdits } from './settings-draft.ts';

test('the switch keeps the edits and takes its own new value', () => {
  const draft = { enabled: false, seconds: 90 };
  assert.deepEqual(keepEdits(draft, { enabled: true, seconds: 60 }, ['enabled']), {
    enabled: true,
    seconds: 90
  });
  assert.deepEqual(draft, { enabled: false, seconds: 90 });
});

test('without a draft the saved settings are the draft', () => {
  const saved = { enabled: true, seconds: 60 };
  assert.equal(keepEdits(null, saved, ['enabled']), saved);
});
