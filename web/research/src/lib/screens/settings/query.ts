/** Settings queries and mutations (stack skill thunks): the settings rows, which AI does each job, the instructions
 *  versions, and the settings API reads; writes go through write.ts. */
import { createQuery } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { listSettings, getPolicy, getPrompts, type Setting } from '#lib/api';
import { getCatalog, listServices, getResolved, getBudgets, getKnobs, getHistory, getGate, getTrading, getTeam, getConnections, getSizes } from '#lib/api/settings';

export { useMoneyHome } from '#lib/shell/query';
export { useProviders } from '#lib/screens/money/query';

export const useSettings = () => createQuery(() => ({ queryKey: keys.settings.all(), queryFn: listSettings, staleTime: 60_000 }));
export const usePolicy = () => createQuery(() => ({ queryKey: keys.settings.one('policy'), queryFn: getPolicy, staleTime: 60_000, retry: false }));
export const usePrompts = () => createQuery(() => ({ queryKey: keys.settings.one('prompts'), queryFn: getPrompts, staleTime: 60_000, retry: false }));

/** Reads one setting's value from the list (undefined while loading, null when absent). */
export const settingOf = (rows: Setting[] | undefined, key: string): unknown => (rows ? (rows.find((r) => r.key === key)?.value ?? null) : undefined);


// The settings API (migration 0016): one query per section; writes go through useSettingsWrite (write.ts).
const one = (k: string) => keys.settings.one(k);
export const useServices = () => createQuery(() => ({ queryKey: one('services'), queryFn: listServices, staleTime: 30_000, retry: false }));
export const useCatalog = () => createQuery(() => ({ queryKey: one('catalog'), queryFn: getCatalog, staleTime: 300_000, retry: false }));
export const useResolved = () => createQuery(() => ({ queryKey: one('resolved'), queryFn: getResolved, staleTime: 30_000, retry: false }));
export const useBudgets = () => createQuery(() => ({ queryKey: one('budgets'), queryFn: getBudgets, staleTime: 30_000, retry: false }));
export const useKnobs = () => createQuery(() => ({ queryKey: one('knobs'), queryFn: getKnobs, staleTime: 60_000, retry: false }));
export const useHistory = () => createQuery(() => ({ queryKey: one('history'), queryFn: () => getHistory(50), staleTime: 15_000, retry: false }));
export const useGate = () => createQuery(() => ({ queryKey: one('gate'), queryFn: getGate, staleTime: 300_000, retry: false }));
export const useTrading = () => createQuery(() => ({ queryKey: one('trading'), queryFn: getTrading, staleTime: 60_000, retry: false }));
export const useTeam = () => createQuery(() => ({ queryKey: one('team'), queryFn: getTeam, staleTime: 300_000, retry: false }));
export const useConnections = () => createQuery(() => ({ queryKey: one('connections'), queryFn: getConnections, staleTime: 60_000, retry: false }));
export const useSizes = () => createQuery(() => ({ queryKey: one('sizes'), queryFn: getSizes, staleTime: 300_000, retry: false }));
