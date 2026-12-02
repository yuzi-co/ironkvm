import { useEffect, useState } from 'react';

import type { Reply } from '@/lib/http.ts';
import { pollWhileVisible } from '@/lib/visible-poll.ts';

import { useStableCallback } from './useStableCallback.ts';

// usePolledState is the server's answer to load, read at once and then every
// ms while the tab is visible. A failed read keeps the last answer and sets
// isStale until one succeeds. refresh reads now.
export function usePolledState<T>(load: () => Promise<Reply<T>>, ms: number) {
  const [data, setData] = useState<T | null>(null);
  const [isStale, setIsStale] = useState(false);

  const refresh = useStableCallback(() =>
    load()
      .then((rsp) => {
        if (rsp.code === 0) setData(rsp.data);
        setIsStale(rsp.code !== 0);
      })
      .catch(() => setIsStale(true))
  );

  useEffect(() => {
    refresh();
    return pollWhileVisible(refresh, ms);
  }, [refresh, ms]);

  return { data, isStale, refresh };
}
