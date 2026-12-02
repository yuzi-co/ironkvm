import { atom } from 'jotai';

import * as api from '@/api/power-confirm.ts';
import type { PowerConfirmation } from '@/api/power-confirm.ts';

import { polledAtom } from './polled.ts';

// How often the presses the agent asked for are read where the server does
// not push them. A press waits a minute for a person, so a short delay
// matters; the answer is a short list from memory.
const POLL_MS = 2000;

const pending = polledAtom<PowerConfirmation[]>({
  initial: [],
  load: api.listPowerConfirmations,
  parse: (data) => (Array.isArray(data) ? data : []),
  ms: POLL_MS,
  pushed: 'power-confirmations'
});

// pendingPowerConfirmationsAtom is the one reader of the pending presses. The
// prompt over the desktop and the one in the chat panel both use it, so the
// board answers one page once however many are on screen, and not at all
// while the tab is hidden or nobody who may answer is signed in.
export const pendingPowerConfirmationsAtom = pending.value;

// refreshPowerConfirmations reads the list now, as when the chat socket says
// a press changed. It does nothing while no prompt is on screen.
export const refreshPowerConfirmations = pending.refresh;

// dropPowerConfirmationAtom removes an answered press at once, before the
// list is read again.
export const dropPowerConfirmationAtom = atom(null, (get, set, id: string) => {
  set(
    pending.value,
    get(pending.value).filter((c) => c.id !== id)
  );
});
