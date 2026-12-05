import { QueryClient } from '@tanstack/svelte-query';

/** The one cache. Live screen queries pass staleTime 60_000 (the memo's freshness tiers). */
export const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 300_000, gcTime: 600_000, retry: 1, refetchOnWindowFocus: false, refetchOnReconnect: true } },
});
