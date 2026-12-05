/**
 * Queue queries (stack skill thunks). The board sits under the job key, so the event stream's job events (the bridge
 * queues ['job'] for each) refresh it without a second socket; it also polls every 4 s while anything runs or waits
 * in line, so the line moves even between events, and every 30 s when the queue is empty. The three writes are
 * pessimistic (rung 1): nothing in the cache changes until the core answers, then the job queries refetch.
 */
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getQueue, postFront, postCancel, postQueueUndo, type QueueBoard } from './api';

export const queueKey = () => keys.job.list({ view: 'queue' });
export const useQueue = () => createQuery(() => ({
  queryKey: queueKey(), queryFn: getQueue, staleTime: 2000,
  refetchInterval: (q: { state: { data?: QueueBoard } }) => (q.state.data && (q.state.data.running.length || q.state.data.next_total) ? 4000 : 30_000),
}));

const settle = (qc: ReturnType<typeof useQueryClient>) => qc.invalidateQueries({ queryKey: keys.job.all() });

export const useFront = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: (jobId: string) => postFront(jobId), onSettled: () => settle(qc) }));
};
export const useCancel = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: (jobId: string) => postCancel(jobId), onSettled: () => settle(qc) }));
};
export const useQueueUndo = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: (actionId: string) => postQueueUndo(actionId), onSettled: () => settle(qc) }));
};
