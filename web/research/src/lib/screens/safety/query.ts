/** The safety check query (stack skill thunk), under the subject entity so an asset's updates refresh it. */
import { createQuery, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getSafety } from './api';

const key = (id: string) => keys.subject.list({ safety: id });

/** Only tokens have a mint to read; anything else never asks. */
export const useSafety = (subject: () => string | null) => createQuery(() => ({
  queryKey: key(subject() ?? 'none'), queryFn: () => getSafety(subject()!), enabled: !!subject(), staleTime: 15 * 60_000, retry: false,
}));

/** Check again: asks the core to refetch and puts the answer in the cache. */
export function useRecheck() {
  const qc = useQueryClient();
  return async (subject: string) => qc.setQueryData(key(subject), await getSafety(subject, true));
}
