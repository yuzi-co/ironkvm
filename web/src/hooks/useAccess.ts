import { useAuth } from '@/contexts/auth.ts';

import {
  menuAllowed,
  settingsAllowed,
  tabAllowed,
  type MenuEntry,
  type SettingsTab
} from '@/lib/access.ts';
import { hasFeature } from '@/lib/server-contract.ts';

import { useServerContract } from './useServerFeature.ts';

// useAccess answers what the signed-in account is offered, from the table in
// lib/access.ts. A tab that needs a feature of the server is not offered
// before the server has said what it has.
export function useAccess() {
  const { account } = useAuth();
  const contract = useServerContract();

  return {
    menu: (entry: MenuEntry) => menuAllowed(entry, account),
    settings: settingsAllowed(account),
    tab: (tab: SettingsTab) =>
      tabAllowed(tab, account, (feature) => contract !== null && hasFeature(contract, feature))
  };
}
