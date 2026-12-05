/**
 * Try this step again queries (stack skill thunks). The preview lives under its target's entity (bundle or run), so an
 * SSE event for the deep dive or the session refreshes it; while a retry is queued or running it is read again every
 * 4 s, which is the live progress. Queueing is pessimistic (it spends money): nothing changes until the core answers,
 * then the target's queries are invalidated. No formatting here.
 */
import { createQuery, createMutation, useQueryClient, type QueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getRetry, postRetry, postRetryUndo, type RetryPreview, type RetryTarget } from './api';

const key = (target: RetryTarget, id: string) => [...(target === 'bundle' ? keys.bundle.one(id) : keys.run.one(id)), 'retry'] as const;
const moving = (p: RetryPreview | undefined) => !!p?.pending && ['queued', 'waiting', 'running'].includes(p.pending.state);

export const useRetryPreview = (target: () => RetryTarget, id: () => string, enabled: () => boolean) => createQuery(() => ({
  queryKey: key(target(), id()), queryFn: () => getRetry(target(), id()), enabled: enabled() && !!id(), staleTime: 15_000, retry: false,
  refetchInterval: (q: { state: { data?: RetryPreview } }) => (moving(q.state.data) ? 4000 : false),
}));
/** The confirm's facts, read fresh each time the operator asks (never a stale cost). */
export const fetchRetryPreview = (qc: QueryClient, target: RetryTarget, id: string) =>
  qc.fetchQuery({ queryKey: key(target, id), queryFn: () => getRetry(target, id), staleTime: 0 });

const settle = (qc: QueryClient, target: RetryTarget, id: string, bundleId?: string) => {
  qc.invalidateQueries({ queryKey: key(target, id) });
  qc.invalidateQueries({ queryKey: target === 'bundle' ? keys.bundle.one(id) : keys.run.one(id) });
  if (bundleId) qc.invalidateQueries({ queryKey: keys.bundle.one(bundleId) });
  qc.invalidateQueries({ queryKey: keys.bundle.all(), exact: true });
};

export const useRetry = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ target, id, step, role }: { target: RetryTarget; id: string; step?: string; role?: string; bundleId?: string }) => postRetry(target, id, step, role),
    onSettled: (_d, _e, { target, id, bundleId }) => settle(qc, target, id, bundleId),
  }));
};

export const useUndoRetry = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ retryId }: { retryId: string; target: RetryTarget; id: string; bundleId?: string }) => postRetryUndo(retryId),
    onSettled: (_d, _e, { target, id, bundleId }) => settle(qc, target, id, bundleId),
  }));
};
