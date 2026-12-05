import { createQuery } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { listJobs, type Job } from '#lib/api';
import type { JobRow } from '#lib/table/declarations/jobs';

/** Live screen queries pass staleTime 60_000 (the memo's freshness tier). */
export const useJobs = () => createQuery(() => ({ queryKey: keys.job.all(), queryFn: listJobs, staleTime: 60_000 }));

const STATUS: Record<string, JobRow['status']> = { queued: 'queued', running: 'running', done: 'done', failed: 'failed', cancelled: 'cancelled' };
export const jobRows = (jobs: Job[] | undefined): JobRow[] => (jobs ?? []).map((j) => ({
  id: j.id, status: STATUS[j.status] ?? 'queued', type: j.kind,
  subject: String((j.subject as Record<string, unknown>)?.name ?? (j.subject as Record<string, unknown>)?.identifier ?? 'n/a'),
  queued_at: j.created_at, started_at: j.started_at, duration: null, cost: null, provider: null,
}));
