import assert from 'node:assert/strict';
import { test } from 'node:test';

import { GRANTS, grantSections, impliedGrants, parseGrants } from './grants.ts';

test('the role decides before the list does', () => {
  assert.deepEqual(parseGrants([], 'admin'), [...GRANTS]);
  assert.deepEqual(parseGrants(['terminal'], 'viewer'), ['console.view']);
});

test('a server without grants leaves a user what the role always had', () => {
  assert.deepEqual(parseGrants(undefined, 'user'), ['console.view', 'console.control', 'power']);
});

test('a user has what the server lists, and nothing this page cannot name', () => {
  assert.deepEqual(parseGrants(['made.up', 'terminal', 'console.view'], 'user'), [
    'console.view',
    'terminal'
  ]);
  assert.deepEqual(parseGrants([], 'user'), []);
});

const catalog = [
  { id: 'console.view', group: 'console', always: true },
  { id: 'console.control', group: 'console' },
  { id: 'library.read', group: 'library' },
  { id: 'library.write', group: 'library', implies: ['library.read'] },
  { id: 'made.up', group: 'other' }
];

test('the editor shows what can be chosen and named', () => {
  assert.deepEqual(
    grantSections(catalog).map((section) => [section.group, section.grants.map((g) => g.id)]),
    [
      ['console', ['console.control']],
      ['library', ['library.read', 'library.write']]
    ]
  );
});

test('a grant brings along what it implies', () => {
  assert.deepEqual(impliedGrants(catalog, ['library.write']), ['library.read']);
  assert.deepEqual(impliedGrants(catalog, ['console.control']), []);
});
