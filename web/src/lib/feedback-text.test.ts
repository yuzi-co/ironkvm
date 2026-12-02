import assert from 'node:assert/strict';
import { test } from 'node:test';

import { failureKind, failureText, isRefused } from './feedback-text.ts';

const t = (key: string) => `<${key}>`;

test('shows the reason an API reply gives', () => {
  assert.equal(failureText({ code: -2, msg: 'port in use' }, 'fallback', t), 'port in use');
});

test('falls back when the reply has no reason', () => {
  assert.equal(failureText({ code: -1, msg: '' }, 'fallback', t), 'fallback');
  assert.equal(failureText({ code: -1 }, 'fallback', t), 'fallback');
  assert.equal(failureText(undefined, 'fallback', t), 'fallback');
  assert.equal(failureText(new Error('boom'), 'fallback', t), 'fallback');
});

test('names a timeout', () => {
  const err = { code: 'ECONNABORTED', message: 'timeout of 60000ms exceeded', request: {} };
  assert.equal(failureKind(err), 'timeout');
  assert.equal(failureText(err, 'fallback', t), '<feedback.timeout>');
});

test('names a request that got no answer', () => {
  const err = { code: 'ERR_NETWORK', message: 'Network Error', request: {} };
  assert.equal(failureKind(err), 'network');
  assert.equal(failureText(err, 'fallback', t), '<feedback.network>');
});

test('uses the reason in an HTTP error body', () => {
  const err = {
    code: 'ERR_BAD_REQUEST',
    request: {},
    response: { status: 400, data: { code: -1, msg: 'invalid parameters' } }
  };
  assert.equal(failureKind(err), 'other');
  assert.equal(failureText(err, 'fallback', t), 'invalid parameters');
});

test('names a request the account may not make', () => {
  const forbidden = {
    code: 'ERR_BAD_REQUEST',
    request: {},
    response: { status: 403, data: 'forbidden' }
  };
  assert.equal(failureText(forbidden, 'fallback', t), '<feedback.forbidden>');
  // A 403 that says why is shown as it is.
  const explained = { ...forbidden, response: { status: 403, data: { msg: 'bad origin' } } };
  assert.equal(failureText(explained, 'fallback', t), 'bad origin');
});

test('a refused request is told apart from one that was never answered', () => {
  assert.equal(isRefused({ response: { status: 403 } }), true);
  assert.equal(isRefused({ response: { status: 401 } }), true);
  // A proxy answers these for a board that is already going down.
  assert.equal(isRefused({ response: { status: 502 } }), false);
  assert.equal(isRefused({ code: 'ERR_NETWORK', request: {} }), false);
  assert.equal(isRefused(undefined), false);
});
