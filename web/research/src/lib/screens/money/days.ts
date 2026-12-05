/** UTC day helpers (cost ledger skill: the billing day is UTC; the local span is the hover). */
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const DAY_MS = 86_400_000;

export const utcDay = (t: number) => new Date(t).toISOString().slice(0, 10);
export const today = (now = Date.now()) => utcDay(now);
/** The UTC day n days before today. */
export const daysAgo = (n: number, now = Date.now()) => utcDay(now - n * DAY_MS);
/** Every UTC day from `from` to `to`, inclusive, oldest first. */
export function dayRange(from: string, to: string): string[] {
  const out: string[] = [];
  for (let t = Date.parse(`${from}T00:00:00Z`); t <= Date.parse(`${to}T00:00:00Z`); t += DAY_MS) out.push(utcDay(t));
  return out;
}
/** "9 Oct". */
export const short = (d: string) => { const x = new Date(`${d}T00:00:00Z`); return `${x.getUTCDate()} ${MONTHS[x.getUTCMonth()]}`; };
/** "Fri 9 Oct 2026". */
export const long = (d: string) => { const x = new Date(`${d}T00:00:00Z`); return `${DAYS[x.getUTCDay()]} ${x.getUTCDate()} ${MONTHS[x.getUTCMonth()]} ${x.getUTCFullYear()}`; };
const pad = (n: number) => String(n).padStart(2, '0');
/** "14:02 UTC". */
export const hhmm = (iso: string | null | undefined) => { if (!iso) return 'n/a'; const d = new Date(iso); return Number.isNaN(d.getTime()) ? 'n/a' : `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())} UTC`; };
/** The UTC day's span in the operator's zone, "9 Oct 13:00 to 10 Oct 13:00 NZDT"; empty when the zone is UTC. */
export function localSpan(d: string): string {
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (zone === 'UTC' || zone === 'Etc/UTC') return '';
  const start = new Date(`${d}T00:00:00Z`);
  const end = new Date(start.getTime() + DAY_MS);
  const f = (x: Date) => { const p = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(x); const g = (t: string) => p.find((q) => q.type === t)?.value ?? ''; return `${g('day')} ${g('month')} ${g('hour')}:${g('minute')}`; };
  const tz = new Intl.DateTimeFormat('en-GB', { timeZoneName: 'short' }).formatToParts(start).find((q) => q.type === 'timeZoneName')?.value ?? '';
  return `${f(start)} to ${f(end)} ${tz}`;
}
