/**
 * AI session words: the one map from a session's status (runs.status, a closed set since migration 0031) to the
 * operator's words. The run page, the deep dive's sessions, Activity and the queue all read it.
 *
 * 'interrupted' is not a failure: a restart (a deploy, a crash) stopped the session, the worker put its job back in
 * line in its old place with no attempt counted, and the spend so far stays in the ledger. A deep dive resumes with
 * the parts that finished. The core says it in the same words (core/internal/queue InterruptedWords).
 */
export const INTERRUPTED = 'Interrupted by a restart, picked up again';

export const RUN_STATUS: Record<string, string> = {
  running: 'Working now', done: 'Finished', failed: 'Stopped', skipped: 'Skipped', interrupted: 'Interrupted',
  queued: 'Queued', cancelled: 'Cancelled',
};

/** A session status as a word: "Interrupted", "Stopped". */
export const runStatusWord = (s: string | null | undefined): string => (s ? RUN_STATUS[s] ?? s : 'Unknown');

export const isInterrupted = (s: string | null | undefined): boolean => s === 'interrupted';
