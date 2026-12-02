import type { Grant } from './grants.ts';
import type { UserRole } from './roles.ts';
import type { ServerFeature } from './server-contract.ts';

// Who is offered what: the menu bar, the switches that hide its icons, and
// the settings tabs all read this table, so they cannot disagree. The server
// decides again on every request (server/middleware/grant_policy.go).

export type AccessAccount = { role: UserRole; grants: readonly Grant[] };

// Any of the grants opens an entry. Every account holds console.view, and a
// viewer holds nothing else.
type Rule = { grants: readonly Grant[] };

const everyone: Rule = { grants: ['console.view'] };
const control: Rule = { grants: ['console.control'] };

// The entries of the menu bar, by the ids the browser stores hidden ones
// under.
const MENU = {
  screen: everyone,
  speaker: everyone,
  fullscreen: everyone,
  collapse: everyone,
  keyboard: control,
  virtualKeyboard: control,
  ledStatus: control,
  mouse: control,
  text: control,
  roomMic: control,
  media: { grants: ['library.read'] },
  terminal: { grants: ['terminal'] },
  script: { grants: ['terminal'] },
  wol: { grants: ['power'] },
  picoclaw: { grants: ['ai'] },
  power: { grants: ['power'] }
} as const satisfies Record<string, Rule>;

// The entries of the Tools menu, which is on the bar for an account that has
// one of them.
const TOOLS = ['script', 'wol', 'picoclaw'] as const;

export type MenuEntry = keyof typeof MENU | 'tools';

export const MENU_ENTRIES = [...Object.keys(MENU), 'tools'] as MenuEntry[];

type TabRule = {
  // Any of these opens it. A tab without grants is for administrators.
  grants?: readonly Grant[];
  // A server without any of these has nothing for the tab to talk to.
  features?: readonly ServerFeature[];
};

const TABS = {
  about: everyone,
  account: everyone,
  apiKeys: everyone,
  preferences: everyone,
  device: { grants: ['device', 'reboot'] },
  performance: { grants: ['device'] },
  watchdog: {},
  dashcam: { features: ['dashcam'] },
  hostLog: { features: ['host-log'] },
  update: { grants: ['update'] },
  // Backup holds the settings file and the diagnostics bundle.
  backup: { features: ['settings-backup', 'diagnostics-bundle'] },
  network: { grants: ['network', 'device'] },
  vpn: { grants: ['vpn'] },
  ssh: { grants: ['ssh'] },
  vnc: {},
  whep: { features: ['whep'] },
  rtsp: { features: ['rtsp'] },
  srt: { features: ['srt'] },
  audit: { features: ['audit-log'] },
  tls: { grants: ['network'] },
  ipmi: {},
  redfish: {},
  mcp: { grants: ['mcp'] },
  notifications: { features: ['notifications'] },
  nut: { features: ['nut-client'] },
  netboot: {},
  media: { grants: ['library.write'] }
} as const satisfies Record<string, TabRule>;

export type SettingsTab = keyof typeof TABS;

export const SETTINGS_TABS = Object.keys(TABS) as SettingsTab[];

// menuAllowed reports whether an account is offered an entry of the bar.
export function menuAllowed(entry: MenuEntry, account: AccessAccount): boolean {
  if (entry === 'tools') return TOOLS.some((tool) => menuAllowed(tool, account));
  return MENU[entry].grants.some((grant) => account.grants.includes(grant));
}

// settingsAllowed reports whether an account has the Settings button. A
// viewer gets Sign out in its place.
export function settingsAllowed(account: AccessAccount): boolean {
  return account.role !== 'viewer';
}

// tabAllowed reports whether an account has a settings tab, on a server whose
// features hasFeature knows.
export function tabAllowed(
  tab: SettingsTab,
  account: AccessAccount,
  hasFeature: (feature: ServerFeature) => boolean
): boolean {
  if (!settingsAllowed(account)) return false;
  const { grants, features }: TabRule = TABS[tab];
  if (features && !features.some(hasFeature)) return false;
  return account.role === 'admin' || !!grants?.some((grant) => account.grants.includes(grant));
}
