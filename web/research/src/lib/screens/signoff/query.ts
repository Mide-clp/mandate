/**
 * Sign-off queries (stack skill thunks). The list sits under 'signoff'; the event stream's candidate.signoff and
 * scout.verdict events refresh it (lib/events/bridge.ts). Decisions are pessimistic: rows move when the core answers.
 */
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getSignoff, postSignoff, type SignoffDecision } from './api';

export const signoffKey = () => ['signoff', 'board'] as const;
export const useSignoff = () => createQuery(() => ({ queryKey: signoffKey(), queryFn: getSignoff, staleTime: 5000, refetchInterval: 60_000 }));
export const useSignoffDecide = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ d, ids }: { d: SignoffDecision; ids: string[] }) => postSignoff(d, ids),
    onSettled: () => {
      for (const k of [['signoff'], ['controls'], keys.needs_you.all(), keys.job.all(), keys.candidate.all(), ['research']]) qc.invalidateQueries({ queryKey: k });
    },
  }));
};
