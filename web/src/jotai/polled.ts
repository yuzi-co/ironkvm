import { atom } from 'jotai';

import type { Reply } from '@/lib/http.ts';
import { pollUnlessPushed } from '@/lib/push-client.ts';
import type { PushedState } from '@/lib/state-push.ts';
import { pollWhileVisible } from '@/lib/visible-poll.ts';

type Options<T> = {
  initial: T;
  load: () => Promise<Reply>;
  // The value from the reply's data, or from a push of it.
  parse: (data: any) => T;
  ms: number;
  // The state the server pushes in place of the poll, where it does.
  pushed?: PushedState;
};

// polledAtom is the one reader of something on the board. Every component that
// uses the atom shares its poll, and none runs while the tab is hidden or the
// atom is not on screen. A failed poll keeps the last value.
//
// Writing the atom sets the value here. A poll that was already in flight then
// does not put the old value back.
export function polledAtom<T>({ initial, load, parse, ms, pushed }: Options<T>) {
  const base = atom<T>(initial);
  let version = 0;
  // The mounted atom's reader, for refresh.
  let read: (() => void) | null = null;

  base.onMount = (set) => {
    let active = true;

    const reader = () => {
      const started = version;
      load()
        .then((rsp) => {
          if (active && rsp.code === 0 && started === version) set(parse(rsp.data));
        })
        .catch(() => {});
    };
    const accept = (data: unknown) => {
      // A poll still in flight is older than the push.
      version += 1;
      set(parse(data));
    };

    read = reader;
    reader();
    const stop = pushed
      ? pollUnlessPushed(pushed, accept, reader, ms)
      : pollWhileVisible(reader, ms);
    return () => {
      active = false;
      if (read === reader) read = null;
      stop();
    };
  };

  const value = atom(
    (get) => get(base),
    (_get, set, next: T) => {
      version += 1;
      set(base, next);
    }
  );

  // refresh reads now. It does nothing while the atom is not on screen.
  return { value, refresh: () => read?.() };
}
