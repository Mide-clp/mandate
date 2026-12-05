/** Asset page queries (stack skill thunks). Keys start with the subject entity so the bridge invalidates them. */
import { createQuery } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getPosition, getFundamentals, listAssetDives, getCmc } from './api';
import { getAsks } from './asks';

/** What you hold across every book, and its value day by day; asked again with the price rhythm. */
export const usePosition = (id: () => string) => createQuery(() => ({
  queryKey: [...keys.subject.one(id()), 'position'], queryFn: () => getPosition(id()), enabled: !!id(), staleTime: 60_000, refetchInterval: 5 * 60_000, retry: 1,
}));
/** A stock's fundamentals from the nightly data snapshot; only asked for a stock. */
export const useFundamentals = (id: () => string | null) => createQuery(() => ({
  queryKey: [...keys.subject.one(id() ?? ''), 'fundamentals'], queryFn: () => getFundamentals(id()!), enabled: !!id(), staleTime: 30 * 60_000, retry: 1,
}));
/** The asset's deep dives, filtered in the core. */
export const useAssetDives = (id: () => string) => createQuery(() => ({
  queryKey: [...keys.bundle.all(), 'subject', id()], queryFn: () => listAssetDives(id()), enabled: !!id(), staleTime: 60_000,
}));
/** Ask Mandate: what a question costs now and the asset's questions; asked every 5 s while one is being answered. */
export const useAsks = (id: () => string) => createQuery(() => ({
  queryKey: [...keys.subject.one(id()), 'asks'], queryFn: () => getAsks(id()), enabled: !!id(), staleTime: 30_000, retry: 1,
  refetchInterval: (q: { state: { data?: { open: boolean } } }) => (q.state.data?.open ? 5_000 : false),
}));
/** CoinMarketCap's stored profile of a crypto asset; only asked for crypto, it changes weekly. */
export const useCmc = (id: () => string | null) => createQuery(() => ({
  queryKey: [...keys.subject.one(id() ?? ''), 'cmc'], queryFn: () => getCmc(id()!), enabled: !!id(), staleTime: 30 * 60_000, retry: 1,
}));
