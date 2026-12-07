// The words for a daily limit, the same plain tone on every page: which of Mandate's daily limits was reached, what
// still works, and the time it resets in the visitor's own time (drawn by kit/Resets.svelte). Never the person's
// history, never a countdown. A refusal's answer may carry limit: {what, used, of, resets_at}.
import { ApiError } from '$lib/api';

export type Limit = { what?: string; used?: number | null; of?: number | null; resets_at?: string | null };
/** The limit a refusal carries, when it says. */
export const limitOf = (e: unknown): Limit => (e instanceof ApiError ? ((e.body.limit as Limit | undefined) ?? { resets_at: (e.body.resets_at as string | undefined) ?? null }) : {});
/** "You've reached today's limit for check-ups." */
export const reachedLine = (what: string) => `You've reached today's limit for ${what}.`;
/** The reset as plain words, for a sentence that cannot hold the hover: "01:00". */
export function resetWords(at?: string | null): string {
  const d = new Date();
  const when = at && !Number.isNaN(Date.parse(at)) ? new Date(at) : new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate() + 1));
  return when.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
}
