/**
 * The Undo toast for book removals (M7): the change has landed, the core keeps what it removed for a few seconds, and
 * the toast's Undo puts it back. A 409 means the window closed; the words say so instead of a raw error.
 */
import { toast } from 'svelte-sonner';
import { ApiError } from '#lib/api';
import type { UndoTicket } from './api';

export function offerUndo(done: string, t: Partial<UndoTicket> | undefined, undo: (token: string) => Promise<unknown>, back: string) {
  const token = t?.undo_token;
  if (!token) { toast(done); return; }
  toast(done, {
    duration: Math.max(4000, (t.undo_ms ?? 10_000) - 500),
    action: { label: 'Undo', onClick: async () => {
      try { await undo(token); toast(back); }
      catch (e) { toast(e instanceof ApiError && e.status === 409 ? 'Too late to undo; the change has landed.' : `Undo failed: ${(e as Error).message}.`); }
    } },
  });
}
