import { useCallback } from 'react';
import { useAuth } from '@/contexts/auth.ts';

import type { Grant } from '@/lib/grants.ts';

// useCan answers whether the signed-in account may do what a grant names. The
// server refuses the rest; the page uses this to not offer it.
export function useCan() {
  const { grants } = useAuth().account;
  return useCallback((grant: Grant) => grants.includes(grant), [grants]);
}
