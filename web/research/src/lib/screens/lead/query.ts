/**
 * Lead queries (stack skill thunks). Everything is keyed under 'lead' so one decision refreshes the page; every write
 * also refreshes the bell (one notification per chain), the queue and the controls. Verbs are pessimistic: a chain
 * moves when the core answers.
 */
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { getLead, getChains, getWatching, getTrackRecord, getCost, postChainDecision, postStepDecision, patchChain, postReview, postUndo, putSwitch,
  postRunNow, putTrust, type ChainPatch } from './api';

export const leadKey = () => ['lead', 'head'] as const;
const refresh = (qc: ReturnType<typeof useQueryClient>) => {
  for (const k of [['lead'], ['notifications'], ['queue'], ['controls'], ['stages']]) qc.invalidateQueries({ queryKey: k });
};

export const useLead = () => createQuery(() => ({ queryKey: leadKey(), queryFn: getLead, staleTime: 5000, refetchInterval: 30_000 }));
export const usePending = () => createQuery(() => ({ queryKey: ['lead', 'chains', 'pending'], queryFn: () => getChains('pending'), staleTime: 5000, refetchInterval: 20_000 }));
export const useHistory = () => createQuery(() => ({ queryKey: ['lead', 'chains', 'history'], queryFn: () => getChains('history'), staleTime: 30_000 }));
export const useWatching = () => createQuery(() => ({ queryKey: ['lead', 'watching'], queryFn: getWatching, staleTime: 60_000 }));
export const useTrackRecord = () => createQuery(() => ({ queryKey: ['lead', 'track'], queryFn: getTrackRecord, staleTime: 60_000 }));
export const useCost = () => createQuery(() => ({ queryKey: ['lead', 'cost'], queryFn: getCost, staleTime: 60_000 }));

export type LeadVerb =
  | { kind: 'chain'; id: string; decision: 'accept' | 'deny'; note?: string }
  | { kind: 'step'; id: string; decision: 'accept' | 'deny'; note?: string }
  | { kind: 'patch'; id: string; patch: ChainPatch }
  | { kind: 'review'; id: string; decision: 'continue' | 'stop' }
  | { kind: 'undo'; id: string };

/** One mutation for every decision on the page; each refreshes the page when the core answers. */
export const useLeadVerb = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: (v: LeadVerb): Promise<unknown> => {
      switch (v.kind) {
        case 'chain': return postChainDecision(v.id, v.decision, v.note);
        case 'step': return postStepDecision(v.id, v.decision, v.note);
        case 'patch': return patchChain(v.id, v.patch);
        case 'review': return postReview(v.id, v.decision);
        case 'undo': return postUndo(v.id);
      }
    },
    onSettled: () => refresh(qc),
  }));
};
export const useLeadSwitch = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: ({ on, cost }: { on: boolean; cost?: number }) => putSwitch(on, cost), onSettled: () => refresh(qc) }));
};
export const useRunNow = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: () => postRunNow(), onSettled: () => refresh(qc) }));
};
export const useTrust = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: ({ type, on }: { type: string; on: boolean }) => putTrust(type, on), onSettled: () => refresh(qc) }));
};
