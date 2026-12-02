import type { UserRole } from './roles.ts';

// What an administrator can let an account with the user role do, by the
// server's names (server/authn/grants.go). An administrator may do everything
// and a viewer may only watch.
export const GRANTS = [
  'console.view',
  'console.control',
  'power',
  'medium.attach',
  'library.read',
  'library.write',
  'terminal',
  'device',
  'reboot',
  'ssh',
  'network',
  'update',
  'mcp',
  'vpn',
  'ai'
] as const;

export type Grant = (typeof GRANTS)[number];

const DEFAULT_GRANTS: Grant[] = ['console.view', 'console.control', 'power'];

// parseGrants reads what the server says an account may do. A server without
// grants sends none, and its users may do what the role always could.
export function parseGrants(value: unknown, role: UserRole): Grant[] {
  if (role === 'admin') return [...GRANTS];
  if (role === 'viewer') return ['console.view'];
  if (!Array.isArray(value)) return DEFAULT_GRANTS;
  return GRANTS.filter((grant) => value.includes(grant));
}

// One entry of the catalog, GET /api/auth/grants.
export type GrantInfo = {
  id: string;
  group: string;
  fullControl?: boolean;
  implies?: string[];
  // Every account holds it.
  always?: boolean;
};

// grantSections groups the grants an administrator can choose, in the
// server's order. A grant this page has no name for is left out, and kept on
// the account as it is.
export function grantSections(catalog: GrantInfo[]): { group: string; grants: GrantInfo[] }[] {
  const sections: { group: string; grants: GrantInfo[] }[] = [];
  for (const info of catalog) {
    if (info.always || !(GRANTS as readonly string[]).includes(info.id)) continue;
    const section = sections.find((entry) => entry.group === info.group);
    if (section) section.grants.push(info);
    else sections.push({ group: info.group, grants: [info] });
  }
  return sections;
}

// impliedGrants is what the chosen grants bring along.
export function impliedGrants(catalog: GrantInfo[], chosen: string[]): string[] {
  return catalog.filter((info) => chosen.includes(info.id)).flatMap((info) => info.implies ?? []);
}
