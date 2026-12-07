// The words for a daily limit, the same on every page: which limit, how many a day when Mandate says, and when it
// starts again (drawn by kit/Resets.svelte). A refusal's answer may carry limit: {what, used, of, resets_at}.
import { ApiError } from '$lib/api';

export type Limit = { what?: string; used?: number | null; of?: number | null; resets_at?: string | null };
/** The limit a refusal carries, when it says. */
export const limitOf = (e: unknown): Limit => (e instanceof ApiError ? ((e.body.limit as Limit | undefined) ?? { resets_at: (e.body.resets_at as string | undefined) ?? null }) : {});
/** "You have used today's 10 check-ups." or, when the number is not sent, "You have used today's check-ups." */
export const usedLine = (l: Limit, plural: string) => `You have used today's ${l.of ? `${l.of.toLocaleString('en-US')} ` : ''}${plural}.`;
/** The reset as plain words, for a sentence that cannot hold the hover: "01:00 your time (in about 11 hours)". */
export function resetWords(at?: string | null): string {
  const d = new Date();
  const when = at && !Number.isNaN(Date.parse(at)) ? new Date(at) : new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate() + 1));
  const m = Math.max(1, Math.round((when.getTime() - Date.now()) / 60000));
  const left = m < 60 ? `${m} ${m === 1 ? 'minute' : 'minutes'}` : `${Math.round(m / 60)} ${Math.round(m / 60) === 1 ? 'hour' : 'hours'}`;
  return `${when.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })} your time (in about ${left})`;
}
