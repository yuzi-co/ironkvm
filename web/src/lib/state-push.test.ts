import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import { PUSHED_STATES, StatePush, SUBSCRIBE_MESSAGE, type PushedState } from './state-push.ts';

function fakeEnv(supported = true) {
  const handlers = new Map<string, (data: unknown) => void>();
  const sent: number[][] = [];
  let visible = true;
  let onVisible = () => {};
  let onConnection: (connected: boolean) => void = () => {};
  let support = () => {};
  return {
    sent,
    env: {
      isVisible: () => visible,
      onVisibilityChange: (cb: () => void) => {
        onVisible = cb;
        return () => {};
      },
      send: (data: Uint8Array<ArrayBuffer>) => {
        sent.push([...data]);
        return true;
      },
      on: (type: string, cb: (data: unknown) => void) => {
        handlers.set(type, cb);
        return () => {};
      },
      onConnection: (cb: (connected: boolean) => void) => {
        onConnection = cb;
        cb(true);
        return () => {};
      },
      whenSupported: (cb: () => void) => {
        support = cb;
        if (supported) cb();
      }
    },
    push: (state: PushedState, data: unknown) => handlers.get(`state.${state}`)?.(data),
    show: (value: boolean) => {
      visible = value;
      onVisible();
    },
    connect: (value: boolean) => onConnection(value),
    support: () => support()
  };
}

const last = (sent: number[][]) => sent[sent.length - 1];

test('a state is live from its first push', () => {
  const fake = fakeEnv();
  const got: unknown[] = [];
  const watch = new StatePush(fake.env).watch('gpio', (data) => got.push(data));
  assert.deepEqual(fake.sent, [[SUBSCRIBE_MESSAGE, PUSHED_STATES.gpio]]);
  assert.equal(watch.isLive(), false);

  fake.push('gpio', { pwr: true });
  assert.equal(watch.isLive(), true);
  assert.deepEqual(got, [{ pwr: true }]);
});

test('the server is asked for what is on screen, and for nothing while hidden', () => {
  const fake = fakeEnv();
  const push = new StatePush(fake.env);
  const gpio = push.watch('gpio', () => {});
  const drives = push.watch('drives', () => {});
  assert.deepEqual(last(fake.sent), [SUBSCRIBE_MESSAGE, PUSHED_STATES.gpio | PUSHED_STATES.drives]);
  fake.push('gpio', {});
  fake.push('drives', {});

  fake.show(false);
  assert.deepEqual(last(fake.sent), [SUBSCRIBE_MESSAGE, 0]);
  assert.equal(gpio.isLive(), false);
  // A push that was under way does not count.
  fake.push('gpio', {});
  assert.equal(gpio.isLive(), false);

  fake.show(true);
  assert.deepEqual(last(fake.sent), [SUBSCRIBE_MESSAGE, PUSHED_STATES.gpio | PUSHED_STATES.drives]);
  fake.push('drives', {});
  gpio.stop();
  assert.deepEqual(last(fake.sent), [SUBSCRIBE_MESSAGE, PUSHED_STATES.drives]);
  assert.equal(drives.isLive(), true);
  drives.stop();
  assert.deepEqual(last(fake.sent), [SUBSCRIBE_MESSAGE, 0]);
});

test('a second watcher of a state has it sent again', () => {
  const fake = fakeEnv();
  const push = new StatePush(fake.env);
  push.watch('gpio', () => {});
  push.watch('gpio', () => {});
  assert.equal(fake.sent.length, 2);
  assert.deepEqual(fake.sent[0], fake.sent[1]);
});

test('a lost socket leaves the polls running, and a new one is asked again', () => {
  const fake = fakeEnv();
  const watch = new StatePush(fake.env).watch('hid-status', () => {});
  fake.push('hid-status', {});
  fake.connect(false);
  assert.equal(watch.isLive(), false);
  const count = fake.sent.length;
  fake.connect(true);
  assert.equal(fake.sent.length, count + 1);
  assert.deepEqual(last(fake.sent), [SUBSCRIBE_MESSAGE, PUSHED_STATES['hid-status']]);
  assert.equal(watch.isLive(), false);
});

test('a server without the feature is never asked', () => {
  const fake = fakeEnv(false);
  const watch = new StatePush(fake.env).watch('gpio', () => {});
  fake.show(false);
  fake.show(true);
  fake.connect(false);
  fake.connect(true);
  watch.stop();
  assert.deepEqual(fake.sent, []);
  assert.equal(watch.isLive(), false);
});

test('the server is asked once it is known to have the feature', () => {
  const fake = fakeEnv(false);
  new StatePush(fake.env).watch('gpio', () => {});
  assert.deepEqual(fake.sent, []);
  fake.support();
  assert.deepEqual(fake.sent, [[SUBSCRIBE_MESSAGE, PUSHED_STATES.gpio]]);
});

// The two sides number the states apart, so hold them together.
test('the server registers the same states under the same bits', () => {
  const router = join(
    dirname(fileURLToPath(import.meta.url)),
    ...['..', '..', '..', 'server', 'router', 'state_push.go']
  );
  const go = readFileSync(router, 'utf8');
  const registered = Object.fromEntries(
    [...go.matchAll(/Event: +"state[.]([a-z-]+)",[^B]*Bit: +1 << ([0-9])/g)].map((match) => [
      match[1],
      1 << Number(match[2])
    ])
  );
  assert.deepEqual(registered, { ...PUSHED_STATES });
});
