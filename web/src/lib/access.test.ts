import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import {
  MENU_ENTRIES,
  menuAllowed,
  SETTINGS_TABS,
  settingsAllowed,
  tabAllowed,
  type AccessAccount
} from './access.ts';
import { GRANTS, parseGrants, type Grant } from './grants.ts';
import { SERVER_FEATURES, type ServerFeature } from './server-contract.ts';

const menuDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'pages', 'desktop', 'menu');
const source = (path: string) => readFileSync(join(menuDir, path), 'utf8');

const admin: AccessAccount = { role: 'admin', grants: parseGrants(undefined, 'admin') };
const viewer: AccessAccount = { role: 'viewer', grants: parseGrants(undefined, 'viewer') };
// Every user holds console.view.
const user = (...grants: Grant[]): AccessAccount => ({
  role: 'user',
  grants: ['console.view', ...grants]
});

const everything = () => true;
const nothing = () => false;
const only = (feature: ServerFeature) => (asked: ServerFeature) => asked === feature;

const menuOf = (account: AccessAccount) =>
  MENU_ENTRIES.filter((entry) => menuAllowed(entry, account)).sort();
const tabsOf = (account: AccessAccount) =>
  SETTINGS_TABS.filter((tab) => tabAllowed(tab, account, everything)).sort();

const viewing = ['collapse', 'fullscreen', 'screen', 'speaker'];
const ownTabs = ['about', 'account', 'apiKeys', 'preferences'];

test('an administrator is offered everything, a viewer the picture and the sound', () => {
  assert.deepEqual(menuOf(admin), [...MENU_ENTRIES].sort());
  assert.deepEqual(tabsOf(admin), [...SETTINGS_TABS].sort());
  assert.deepEqual(menuOf(viewer), viewing);
  assert.deepEqual(tabsOf(viewer), []);
  assert.equal(settingsAllowed(viewer), false);
  assert.equal(settingsAllowed(user()), true);
});

test('each grant opens its own entries and tabs, and no other', () => {
  const opens: Partial<Record<Grant, { menu?: string[]; tabs?: string[] }>> = {
    'console.control': {
      menu: ['keyboard', 'ledStatus', 'mouse', 'roomMic', 'text', 'virtualKeyboard']
    },
    power: { menu: ['power', 'tools', 'wol'] },
    'library.read': { menu: ['media'] },
    'library.write': { tabs: ['media'] },
    terminal: { menu: ['script', 'terminal', 'tools'] },
    device: { tabs: ['device', 'network', 'performance'] },
    reboot: { tabs: ['device'] },
    ssh: { tabs: ['ssh'] },
    network: { tabs: ['network', 'tls'] },
    update: { tabs: ['update'] },
    mcp: { tabs: ['mcp'] },
    vpn: { tabs: ['vpn'] },
    ai: { menu: ['picoclaw', 'tools'] }
  };
  for (const grant of GRANTS) {
    const { menu = [], tabs = [] } = opens[grant] ?? {};
    assert.deepEqual(menuOf(user(grant)), [...viewing, ...menu].sort(), grant);
    assert.deepEqual(tabsOf(user(grant)), [...ownTabs, ...tabs].sort(), grant);
  }
});

test('a tab that needs a feature is not there without it', () => {
  const gated = SETTINGS_TABS.filter((tab) => !tabAllowed(tab, admin, nothing)).sort();
  assert.deepEqual(gated, [
    'audit',
    'backup',
    'dashcam',
    'hostLog',
    'notifications',
    'nut',
    'rtsp',
    'srt',
    'whep'
  ]);
  // Either half of Backup is enough.
  assert.equal(tabAllowed('backup', admin, only('settings-backup')), true);
  assert.equal(tabAllowed('backup', admin, only('diagnostics-bundle')), true);
  for (const tab of gated) {
    assert.ok(
      SERVER_FEATURES.some((feature) => tabAllowed(tab, admin, only(feature))),
      tab
    );
  }
});

// The surfaces ask the table by these ids and decide nothing on a grant of
// their own.
test('the bar asks the table about every entry a viewer does not have', () => {
  const text = source('index.tsx');
  for (const entry of MENU_ENTRIES) {
    // Tools shows while one of its entries does.
    if (entry === 'tools' || menuAllowed(entry, viewer)) continue;
    assert.ok(text.includes(`access.menu('${entry}')`), entry);
  }
  assert.ok(text.includes('access.settings'));
});

test('every icon switch is an entry of the table', () => {
  const keys = [...source('settings/preferences/menu-icons.tsx').matchAll(/key: '(\w+)'/g)].map(
    (match) => match[1]
  );
  assert.ok(keys.length > 5);
  assert.deepEqual(
    keys.filter((key) => !(MENU_ENTRIES as string[]).includes(key)),
    []
  );
});

test('every settings page is a tab of the table, and the other way round', () => {
  const text = source('settings/index.tsx');
  const pages = [...text.matchAll(/^ {2}(\w+): \(\) => import/gm)].map((match) => match[1]);
  assert.deepEqual(pages.sort(), [...SETTINGS_TABS].sort());
  const tabs = [...text.matchAll(/\bid: '(\w+)'/g)].map((match) => match[1]);
  assert.deepEqual(tabs.sort(), [...SETTINGS_TABS].sort());
});

test('no surface names a grant itself', () => {
  for (const path of [
    'settings/index.tsx',
    'settings/preferences/menu-icons.tsx',
    'alerts/index.tsx'
  ]) {
    assert.doesNotMatch(source(path), /useCan|\bcan\(/, path);
  }
  // The bar's one other question is about a read, not about an entry.
  const asked = [...source('index.tsx').matchAll(/useCan[(][)][(]'([a-z.]+)'[)]/g)].map(
    (match) => match[1]
  );
  assert.deepEqual(asked, ['device']);
});
