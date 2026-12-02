import { message } from 'antd';

import i18n from '@/i18n/index.ts';
import type { Reply } from '@/lib/http.ts';

import { failureText } from './feedback-text.ts';

// The one way a settings control reports the outcome of a request: a short
// toast on success when asked for, and on failure the server's reason, a
// translated timeout or network message, or the fallback the caller names.

type ResultOptions = {
  success?: string;
  fallback?: string;
  // What to say for a code the page can explain, in place of the server's
  // reason.
  known?: Record<number, string>;
};

export function describeFailure(cause: unknown, fallback?: string): string {
  return failureText(cause, fallback ?? i18n.t('feedback.failed'), (key) => i18n.t(key));
}

export function showFailure(cause: unknown, fallback?: string) {
  message.error(describeFailure(cause, fallback));
}

// showResult reports an API reply and returns whether it succeeded.
export function showResult(
  rsp: Pick<Reply, 'code' | 'msg'>,
  { success, fallback, known }: ResultOptions = {}
): boolean {
  if (rsp.code === 0) {
    if (success) message.success(success);
    return true;
  }

  const text = known?.[rsp.code];
  if (text) message.error(text);
  else showFailure(rsp, fallback);
  return false;
}

// run waits for a request and reports its outcome, whether the server refused
// it or it got no answer. It returns the reply of one that succeeded, and
// otherwise null; it never throws.
export async function run<T>(
  request: Promise<Reply<T>>,
  options: ResultOptions = {}
): Promise<Reply<T> | null> {
  try {
    const rsp = await request;
    return showResult(rsp, options) ? rsp : null;
  } catch (err) {
    showFailure(err, options.fallback);
    return null;
  }
}
