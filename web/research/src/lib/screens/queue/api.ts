/**
 * The job queue (core/internal/api/queue.go and core/internal/queue): the whole line in the worker's claim order, in
 * plain words, and the operator's three writes on it. Every sentence comes from the core; the console formats figures
 * only. Kept beside the screen so parallel branches never edit the same lines of #lib/api.
 */
import { api } from '#lib/api';

export type QueueLinks = { asset?: string; deep_dive?: string; session?: string };
export type QueueRow = {
  id: string; kind: string; word: string; subject: string; title: string; priority: number; you_queued: boolean; by: string;
  created_at: string; links: QueueLinks;
};
export type QueueStep = { key: string; label: string; state: 'done' | 'running' | 'failed' | 'skipped' | 'waiting' };
export type QueueRunning = QueueRow & {
  started_at: string; elapsed_s: number; typical_s: number; remaining_s: number | null; over: boolean; who: string; model?: string; provider?: string;
  cost_usd: string; unpriced: number; steps: QueueStep[]; doing: string; sentence: string;
};
export type QueueNext = QueueRow & {
  position: number; place: string; starts_in_s: number | null; starts_at: string | null; why: string; was_waiting: string; attempts: number;
  cause?: string; can_front: boolean;
  /** A restart stopped it and put it back in its old place (was_waiting says so); not a failure. */
  interrupted?: boolean;
};
export type QueueWaiting = QueueRow & {
  reason: string; resolved: boolean; sentence: string; retry_at: string; parked: boolean; raw: string; can_front: boolean;
  /** Held behind a section paused in Controls (0032); stage names it ("Deep research"). */
  held?: boolean; stage?: string;
  /** Held because its stage reached its daily budget (migration 0033), not paused; held is set too. */
  budget?: boolean;
  /** Held because every AI service it may use is at its own cap or off (13 Oct 2026); held is set too. until is the
   * reset that frees it, "00:00 UTC (1:00 pm NZ)", when one does. raw keeps the worker's own reason for the detail. */
  service?: boolean; until?: string;
};
export type QueueRetryLink = { target: 'bundle' | 'run'; id: string };
export type QueueDone = QueueRow & {
  status: 'done' | 'failed' | 'cancelled'; finished_at: string; took_s: number | null; cost_usd: string; cause?: string; fix?: string; raw?: string;
  retry: QueueRetryLink | null;
};
export type QueueKindCount = { kind: string; word: string; running: number; next: number; waiting: number; done: number; failed: number };
export type QueueTypical = { kind: string; word: string; seconds: number; samples: number; default: boolean };
export type QueueBoard = {
  now: string; stopped: boolean; blocked: string; head: string; detail: string;
  /** "6 deep dives wait for an AI service: DeepSeek's cap is reached and Anthropic is off." */
  service_wait?: string;
  order: { lanes: number; sentence: string; rules: string[] };
  running: QueueRunning[]; next: QueueNext[]; next_total: number; waiting: QueueWaiting[]; waiting_total: number; recent: QueueDone[];
  counts: { running: number; next: number; waiting: number; done: number; failed: number; cancelled: number; yours: number; by_kind: QueueKindCount[] };
  typical: QueueTypical[];
};
/** One job's place in the line (queue.Spot). */
export type QueueSpot = { state: 'next' | 'waiting' | 'running'; position?: number; ahead: number; starts_at?: string | null; words: string };
/** What Move to front, Cancel and Undo answer: the toast's sentence, the place now, and the undo handle. */
export type QueueAnswer = { job_id: string; action_id?: string; undo_ms?: number; message: string; spot?: QueueSpot | null };

const enc = encodeURIComponent;
export const getQueue = () => api.get<QueueBoard>('/api/queue');
export const getQueueSpot = (jobId: string) => api.get<QueueSpot>(`/api/queue/jobs/${enc(jobId)}`);
export const postFront = (jobId: string) => api.post<QueueAnswer>(`/api/queue/${enc(jobId)}/front`);
export const postCancel = (jobId: string) => api.post<QueueAnswer>(`/api/queue/${enc(jobId)}/cancel`);
export const postQueueUndo = (actionId: string) => api.post<QueueAnswer>(`/api/queue/actions/${enc(actionId)}/undo`);
