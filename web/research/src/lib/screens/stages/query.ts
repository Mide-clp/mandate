/**
 * Stage queries (stack skill thunks). Keyed under 'stages': the event bridge queues it for any find, deep dive, job,
 * asset, report or controls event, and the rail polls every 15 s while anything runs (30 s otherwise), so the counts
 * move between events too.
 */
import { createQuery } from '@tanstack/svelte-query';
import { getStages, getStagePage, type PageKey, type StagesBody } from './api';

export const stagesKey = () => ['stages', 'rail'] as const;
export const stagePageKey = (k: PageKey) => ['stages', 'page', k] as const;
const busy = (b: StagesBody | undefined) => !!b?.stages.some((s) => s.running > 0);

export const useStages = (enabled: () => boolean = () => true) => createQuery(() => ({
  queryKey: stagesKey(), queryFn: getStages, staleTime: 5000, enabled: enabled(),
  refetchInterval: (q: { state: { data?: StagesBody } }) => (busy(q.state.data) ? 15_000 : 30_000),
}));
export const useStagePage = (key: () => PageKey) => createQuery(() => ({
  queryKey: stagePageKey(key()), queryFn: () => getStagePage(key()), staleTime: 5000, refetchInterval: 30_000,
}));
