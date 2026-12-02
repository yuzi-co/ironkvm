import { atom } from 'jotai';

import * as api from '@/api/vm';

import { polledAtom } from './polled.ts';

// The host's front panel as the board reads it: the power LED, whether its
// header is wired, and the HDD LED where the board has one.
export type Gpio = {
  pwr: boolean;
  ledConnected: boolean;
  hasHdd: boolean;
  hdd: boolean;
};

const GPIO_POLL_MS = 5000;

const gpio = polledAtom<Gpio | null>({
  initial: null,
  load: api.getGpio,
  parse: (data) => ({
    pwr: !!data.pwr,
    ledConnected: !!data.ledConnected,
    hasHdd: !!data.hasHdd,
    hdd: !!data.hdd
  }),
  ms: GPIO_POLL_MS,
  pushed: 'gpio'
});

// gpioAtom is the one reader of /api/vm/gpio, for the power menu and the
// settings pages that show the LED. It is null until the first answer.
export const gpioAtom = atom((get) => get(gpio.value));

// ledConnectedAtom writes the "power LED connected" switch into the shared
// state once the board has taken it, so every view shows it at once.
export const ledConnectedAtom = atom(
  (get) => get(gpio.value)?.ledConnected ?? false,
  (get, set, connected: boolean) => {
    const prev = get(gpio.value);
    set(gpio.value, {
      pwr: prev?.pwr ?? false,
      hasHdd: prev?.hasHdd ?? false,
      hdd: prev?.hdd ?? false,
      ledConnected: connected
    });
  }
);
