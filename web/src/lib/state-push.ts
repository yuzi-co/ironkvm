// The board's states the server pushes over the input socket (feature
// "state-push", server/service/ws/state_push.go), in place of polls. The page
// asks for the ones on screen while it is visible, and gets each at once and
// then on change.
//
// A poll stays behind each one: a state counts as live only from its first
// message until the socket drops, the page hides or nobody shows it. So a
// server without the feature, a refused account and a lost socket all leave
// the page polling as before.
//
// This module runs under node --test as well, so the socket and the document
// are handed to it.

import type { PollEnv } from './visible-poll.ts';

// The bit that asks for each state, as the server numbers them. The message
// type is "state." and the name.
export const PUSHED_STATES = {
  'power-confirmations': 1,
  gpio: 2,
  'hid-status': 4,
  drives: 8
} as const;

export type PushedState = keyof typeof PUSHED_STATES;

// The socket's message type, followed by the bits of the states wanted.
export const SUBSCRIBE_MESSAGE = 5;

export type PushEnv = Pick<PollEnv, 'isVisible' | 'onVisibilityChange'> & {
  send: (data: Uint8Array<ArrayBuffer>) => boolean;
  // Calls cb with the data of each message of a type.
  on: (type: string, cb: (data: unknown) => void) => () => void;
  // Calls cb when the socket opens and closes, and now.
  onConnection: (cb: (connected: boolean) => void) => () => void;
  // Calls cb once the server is known to have the feature.
  whenSupported: (cb: () => void) => void;
};

export class StatePush {
  private readonly env: PushEnv;
  private readonly shown = new Map<PushedState, Set<(data: unknown) => void>>();
  private readonly live = new Set<PushedState>();
  private started = false;
  private supported = false;
  private connected = false;
  private asked = 0;

  // The field is assigned by hand: node's type stripping, which runs the
  // tests, does not accept constructor parameter properties.
  constructor(env: PushEnv) {
    this.env = env;
  }

  // watch calls cb with each push of a state until stop. isLive says whether
  // the pushes stand in for a poll now.
  watch(
    state: PushedState,
    cb: (data: unknown) => void
  ): { isLive: () => boolean; stop: () => void } {
    this.start();
    const watchers = this.shown.get(state) ?? new Set();
    this.shown.set(state, watchers);
    watchers.add(cb);
    // A state that is already pushed is asked for again: the server then
    // sends it at once, as a new watcher needs it.
    this.ask(watchers.size > 1);

    return {
      isLive: () => this.live.has(state),
      stop: () => {
        watchers.delete(cb);
        if (watchers.size === 0) this.shown.delete(state);
        this.ask();
      }
    };
  }

  private start() {
    if (this.started) return;
    this.started = true;
    for (const state of Object.keys(PUSHED_STATES) as PushedState[]) {
      this.env.on(`state.${state}`, (data) => {
        // One that was asked for before the page hid may still arrive.
        if (!(this.asked & PUSHED_STATES[state])) return;
        this.live.add(state);
        this.shown.get(state)?.forEach((cb) => cb(data));
      });
    }
    this.env.onVisibilityChange(() => this.ask());
    this.env.onConnection((connected) => {
      this.connected = connected;
      // A new socket has been asked for nothing.
      this.asked = 0;
      this.live.clear();
      this.ask();
    });
    this.env.whenSupported(() => {
      this.supported = true;
      this.ask();
    });
  }

  // ask tells the server what is on screen, when that has changed.
  private ask(again = false) {
    let wanted = 0;
    if (this.supported && this.connected && this.env.isVisible()) {
      for (const state of this.shown.keys()) wanted |= PUSHED_STATES[state];
    }
    if (wanted === this.asked && !(again && wanted)) return;
    if (!this.connected || !this.env.send(new Uint8Array([SUBSCRIBE_MESSAGE, wanted]))) {
      wanted = 0;
    }
    this.asked = wanted;
    for (const state of [...this.live]) {
      if (!(wanted & PUSHED_STATES[state])) this.live.delete(state);
    }
  }
}
