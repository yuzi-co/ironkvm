import { useEffect, useState } from 'react';
import { message } from 'antd';

import { showFailure, showResult } from '@/lib/feedback.ts';
import type { Reply } from '@/lib/http.ts';
import { keepEdits } from '@/lib/settings-draft.ts';
import { pollWhileVisible } from '@/lib/visible-poll.ts';
import { useStableCallback } from '@/hooks/useStableCallback.ts';

// The server saved the settings, but the service cannot listen.
const SAVED_NOT_LISTENING = -3;

type Options<S, D> = {
  load: () => Promise<Reply<S>>;
  // What the fields edit, from the settings as the server holds them.
  draftOf: (settings: S) => D;
  // The draft as it would be saved, where that differs from what was typed.
  clean?: (draft: D) => D;
  failed: string;
  saved: string;
  onSaved?: () => void;
  // The reply to a save carries no settings, so they are read back.
  readBack?: boolean;
  // Set on a page whose settings also carry its live state: they are read
  // again this often, and a failed read sets isStale instead of a message.
  pollMs?: number;
};

type SaveOptions<S, D> = {
  // What the server holds after the save, where the reply does not say.
  next?: S;
  // The keys of the draft this save was about. The rest of the draft keeps
  // its edits; without keep, the whole draft becomes what was saved.
  keep?: (keyof D)[];
  // What to say for a code of this request, in place of the server's reason.
  refusals?: Record<number, string>;
};

// useSettingsForm holds the settings of a page as the server has them and the
// draft its fields edit, and saves them.
export function useSettingsForm<S, D extends object>(options: Options<S, D>) {
  const { draftOf, failed, pollMs } = options;
  const [settings, setSettings] = useState<S | null>(null);
  const [draft, setDraft] = useState<D | null>(null);
  const [isSaving, setIsSaving] = useState(false);
  const [isStale, setIsStale] = useState(false);

  function accept(next: S, keep?: (keyof D)[]) {
    setSettings(next);
    setDraft((current) => (keep ? keepEdits(current, draftOf(next), keep) : draftOf(next)));
  }

  const reload = useStableCallback((keep?: (keyof D)[]) =>
    options
      .load()
      .then((rsp) => {
        if (rsp.code !== 0) throw rsp;
        accept(rsp.data, keep);
        setIsStale(false);
      })
      .catch((err) => (pollMs ? setIsStale(true) : showFailure(err, failed)))
  );

  useEffect(() => {
    void reload();
    // A poll must not throw away the fields being edited.
    return pollMs ? pollWhileVisible(() => void reload([]), pollMs) : undefined;
  }, [reload, pollMs]);

  // save answers whether the request succeeded, and reports it either way.
  async function save(request: Promise<Reply>, { next, keep, refusals }: SaveOptions<S, D> = {}) {
    setIsSaving(true);
    try {
      const rsp = await request;
      if (options.readBack) {
        if (rsp.code === 0 || rsp.code === SAVED_NOT_LISTENING) void reload(keep);
      } else if (rsp.code === 0) {
        accept(next ?? rsp.data, keep);
      }
      const refusal = refusals?.[rsp.code];
      if (refusal) {
        message.error(refusal);
        return false;
      }
      if (!showResult(rsp, { success: options.saved, fallback: failed })) return false;
      options.onSaved?.();
      return true;
    } catch (err) {
      showFailure(err, failed);
      return false;
    } finally {
      setIsSaving(false);
    }
  }

  function update(change: Partial<D>) {
    setDraft((current) => (current ? { ...current, ...change } : current));
  }

  const edited = draft && (options.clean?.(draft) ?? draft);
  const isDirty =
    !!edited && !!settings && JSON.stringify(edited) !== JSON.stringify(draftOf(settings));

  return { settings, draft, edited, isDirty, isSaving, isStale, update, save };
}
