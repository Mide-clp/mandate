/**
 * Thesis queries (stack skill thunks). Keyed under the `job` entity so a thesis_build or a check finishing (job events
 * on the stream) reads them again; a build that is queued or running is also polled every 15 s.
 */
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getSubjectThesis, getThesisStates, acceptThesis, rejectThesis, buildThesis, rebuildThesis, type ThesisView } from './api';

export const thesisKey = (id: string) => keys.job.list({ thesis: id });
export const thesisStatesKey = () => keys.job.list({ thesisStates: true });
const live = (v: ThesisView | undefined) => v?.build?.status === 'queued' || v?.build?.status === 'running';

export const useSubjectThesis = (id: () => string | null) => createQuery(() => ({
  queryKey: thesisKey(id() ?? ''), queryFn: () => getSubjectThesis(id()!), enabled: !!id(), staleTime: 15_000, retry: false,
  refetchInterval: (q: { state: { data?: ThesisView } }) => (live(q.state.data) ? 15_000 : false),
}));
export const useThesisStates = () => createQuery(() => ({
  queryKey: thesisStatesKey(), queryFn: getThesisStates, staleTime: 30_000, retry: false, refetchInterval: 60_000,
}));

/** Accept, reject, build and rebuild, each reading the thesis, the states and the watchlist's theses again. */
export function useThesisWrites() {
  const qc = useQueryClient();
  const settle = async (sid: string) => {
    await Promise.all([qc.invalidateQueries({ queryKey: thesisKey(sid) }), qc.invalidateQueries({ queryKey: thesisStatesKey() }),
      qc.invalidateQueries({ queryKey: keys.watchlist.all() })]);
  };
  const accept = createMutation(() => ({ mutationFn: ({ id }: { id: string; sid: string }) => acceptThesis(id), onSuccess: (_d, v) => settle(v.sid) }));
  const reject = createMutation(() => ({ mutationFn: ({ id }: { id: string; sid: string }) => rejectThesis(id), onSuccess: (_d, v) => settle(v.sid) }));
  const build = createMutation(() => ({ mutationFn: ({ sid }: { sid: string }) => buildThesis(sid), onSuccess: (_d, v) => settle(v.sid) }));
  const rebuild = createMutation(() => ({ mutationFn: ({ id, sid }: { id: string; sid: string }) => rebuildThesis(sid, id), onSuccess: (_d, v) => settle(v.sid) }));
  return { accept, reject, build, rebuild };
}
