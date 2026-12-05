/**
 * Activity's fixed phrase tables and formatters (narration and plain-language skills). Sentences about the mandate
 * come from the server (GET /api/activity, GET /api/tape); these are the column formats, the next-expected phrase
 * from the closed enum, and the small templates the log screen's lede is written from.
 */
import type { NextExpected, TapeRow } from '#lib/api';

const pad = (n: number) => String(n).padStart(2, '0');
export const hhmm = (iso: string | number | Date) => { const d = new Date(iso); return Number.isNaN(d.getTime()) ? 'n/a' : `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`; };
export const hhmmss = (iso: string | number | Date) => { const d = new Date(iso); return Number.isNaN(d.getTime()) ? 'n/a' : `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`; };
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
export const dayKey = (iso: string) => iso.slice(0, 10);
/** "Sunday 11 October" for the wire's day ornament; "Today" and "Yesterday" for the two nearest UTC days. */
export function dayLabel(key: string, now: number): string {
  const d = new Date(`${key}T00:00:00Z`);
  const today = new Date(now).toISOString().slice(0, 10);
  const yest = new Date(now - 86_400_000).toISOString().slice(0, 10);
  const long = `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
  return key === today ? `Today, ${long}` : key === yest ? `Yesterday, ${long}` : long;
}
/** "Thu 8 Oct 10:02" when not today, "10:02" today (narration clock rule). */
export function clockOrDate(iso: string, now: number): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return 'n/a';
  if (d.toISOString().slice(0, 10) === new Date(now).toISOString().slice(0, 10)) return hhmm(d);
  return `${DAYS[d.getUTCDay()].slice(0, 3)} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()].slice(0, 3)} ${hhmm(d)}`;
}
/** Elapsed for a presence line, ticking each second: "48 s", "2 min 14 s", "1 h 04 min". */
export function elapsed(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 60) return `${s} s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ${pad(s % 60)} s`;
  return `${Math.floor(m / 60)} h ${pad(m % 60)} min`;
}

/** Job kinds in words: the one map lives in lib/copy/jobs (Money's ledger reads the same). */
export { kindWord } from '#lib/copy/jobs';
export const capFirst = (s: string) => (s ? s[0].toUpperCase() + s.slice(1) : s);

/** The next expected event in plain words (component-plain-language rewrites of the empty states phrase table). */
export function nextPhrase(n: NextExpected | null | undefined, now: number): string {
  if (!n) return 'Nothing is scheduled.';
  switch (n.kind) {
    case 'feed_check': return `Next look for new coins at ${hhmm(n.at)} UTC.`;
    case 'scout_sweep': return `Next quick screens at ${hhmm(n.at)} UTC.`;
    case 'bundle_finish': return `${n.subject ?? 'A'} deep dive finishes in about ${Math.max(1, Math.ceil((Date.parse(n.at) - now) / 60_000))} min.`;
    case 'cooldown_end': return `${n.provider ?? 'An AI service'} is next tried at ${hhmm(n.at)} UTC.`;
    case 'budget_reset': return 'The daily budget resets at 00:00 UTC.';
    case 'daily_summary': return `Daily summary at ${hhmm(n.at)} UTC.`;
  }
}

/** Actor words on the wire (plain-language replacements; the server's sentence is printed as sent). */
const ACTORS: Record<string, string> = { Gate: 'Safety checks', Scout: 'Quick screen', Synthesis: 'Final review', Contrarian: "Devil's advocate", Scheduler: 'Scheduler', You: 'You', Budget: 'Budget' };
export const actorWord = (a: string) => ACTORS[a] ?? a;

/** One wire row as the console holds it: server tape rows and live SSE rows share this shape. */
export type WireRow = TapeRow & { key: string; live?: boolean; arrived?: number };

/** The log lede's detail: the busiest actor and the error count, written from the rows by template. */
export function logDetail(rows: WireRow[]): string {
  if (!rows.length) return 'Nothing happened in this window.';
  const by = new Map<string, number>();
  let errors = 0;
  for (const r of rows) { const n = r.burst || 1; by.set(r.actor, (by.get(r.actor) ?? 0) + n); if (r.error) errors += n; }
  const [top, n] = [...by.entries()].sort((a, b) => b[1] - a[1])[0];
  const lead = `${actorWord(top)} wrote the most, ${n} ${n === 1 ? 'line' : 'lines'}`;
  return errors ? `${lead}; ${errors} ${errors === 1 ? 'line was' : 'lines were'} a failure.` : `${lead}; nothing failed.`;
}
