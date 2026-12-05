/**
 * Try this step again (core/internal/api/retry.go): what a retry of a deep dive or an AI session would redo, keep and
 * cost, queueing it, and taking it back while its job has not started. Every sentence comes from the core; the console
 * formats nothing of its own. Kept beside the screen so parallel branches never edit the same lines of #lib/api.
 */
import { api } from '#lib/api';

export type RetryTarget = 'bundle' | 'run';
export type RetryStepName = 'synthesis' | 'failed_roles' | 'role' | 'scout' | 'gate';
/** settings.DeepDiveQuote: the expected cost and the AI state it would run in. */
export type RetryCost = {
  usd: string | null; partial: boolean; model: string; provider: string; waiting: boolean; all_off: boolean; sentence: string;
  cap_usd: string | null; daily_usd: string | null; spent_today: string; kill_switch: boolean; sized_on: number;
};
export type RetryWhy = { cause: string; fix?: string; raw?: string; code?: number };
export type RetryOpen = { id: string; kind: string; status: string; created_at: string; started_at?: string | null };
/** place: the job's place in the line while it waits its turn ("4th in line, about 30 minutes"), from the queue. */
export type RetryPending = { id: string; step: string; job_id?: string; state: 'queued' | 'waiting' | 'running' | 'done' | 'failed'; created_at: string; undoable: boolean; progress: string; place?: string };
export type RetryPreview = {
  target: RetryTarget; id: string; bundle_id?: string; candidate_id?: string; subject_id?: string; subject: string;
  step?: RetryStepName; role?: string; runs_again: string[]; kept: string[]; retryable: boolean; blocked?: string; why: RetryWhy | null;
  title?: string; sentence?: string; hint?: string; lines: string[]; confirm?: string; free: boolean; open: RetryOpen | null; pending: RetryPending | null; cost: RetryCost;
};
export type RetryResult = {
  retry: { id: string; step: RetryStepName; job_id?: string; new_job: boolean; created_at: string };
  waiting: boolean; message: string; preview: RetryPreview;
};
export type RetryUndone = { id: string; undone: boolean; message: string };

const enc = encodeURIComponent;
const base = (target: RetryTarget, id: string) => `/api/${target === 'bundle' ? 'bundles' : 'runs'}/${enc(id)}/retry`;
export const getRetry = (target: RetryTarget, id: string) => api.get<RetryPreview>(base(target, id));
/** The step the preview named is sent back, so the job queued is the one the confirm described. */
export const postRetry = (target: RetryTarget, id: string, step?: string, role?: string) =>
  api.post<RetryResult>(base(target, id), target === 'bundle' ? { step, role } : {});
export const postRetryUndo = (retryId: string) => api.post<RetryUndone>(`/api/retries/${enc(retryId)}/undo`);
