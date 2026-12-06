// How Mandate prints numbers, money, times and addresses. Times are UTC, as the core writes them.

// Money as people write it, the core's reading.Money: $16.0 billion, $24.6 million, commas and no cents from $100,
// cents from $1, two significant figures under a dollar ($0.048).
const MINUS = String.fromCharCode(0x2212);
const money = (n: number) => {
  const a = Math.abs(n), sign = n < 0 ? MINUS : '';
  if (a >= 1e9) return `${sign}$${(a / 1e9).toFixed(1)} billion`;
  if (a >= 1e6) return `${sign}$${(a / 1e6).toFixed(1)} million`;
  if (a >= 100) return `${sign}$${Math.round(a).toLocaleString('en-US')}`;
  if (a >= 0.1 || a === 0) return `${sign}$${a.toFixed(2)}`;
  return `${sign}$${Number(a.toPrecision(2))}`;
};
/** Money in the size's precision: $16.0 billion, $1.2 million, $1,227, $21.92, $0.048. */
export const usd = (n: number | null | undefined) => (n == null ? '' : money(n));
/** How many times, as the core's reading.Times: "1 time", "2 times", "1.5 times". */
export const times = (n: number) => {
  const s = String(Number(n.toFixed(2)));
  return s === '1' ? '1 time' : `${s} times`;
};
/** A runway in months, as the core's reading.Months: "11.2 months", "under a week" below 0.1 months. */
export const months = (n: number | null | undefined, fixed = true) => {
  if (n == null) return '';
  if (n >= 0 && n < 0.1) return 'under a week';
  const s = fixed ? n.toFixed(1) : String(Number(n.toFixed(1)));
  return s === '1' || s === '1.0' ? `${s} month` : `${s} months`;
};
/** The same rule; kept as a name for small costs such as AI fees. */
export const usd2 = usd;
export const num = (n: number | null | undefined) => (n == null ? '' : Math.round(n).toLocaleString('en-US'));
/** A token amount as the core prints it (filing.fewTokens): cut down, never rounded up, so a sale and its minimum
 *  read the same on every screen ("19,315 JUP"): whole tokens from 1,000, two decimals below. */
export const tokens = (n: number | null | undefined) => {
  if (n == null) return '';
  if (n >= 1000) return Math.floor(n).toLocaleString('en-US');
  return (Math.floor(n * 100) / 100).toLocaleString('en-US', { maximumFractionDigits: 2 });
};
/** A share as a percent: `digits` decimals from 1% (1 by default), 2 under 1%, "under 0.01%" below that. */
export const pct = (share: number | null | undefined, digits = 1) => {
  if (share == null) return '';
  const p = share * 100, a = Math.abs(p), sign = p < 0 ? MINUS : '';
  if (a === 0) return '0%';
  if (a < 0.01) return 'under 0.01%';
  return sign + a.toFixed(a < 1 ? Math.max(2, digits) : digits) + '%';
};

/** An address in its short form, Abc1…xYz2 (one way everywhere, as the core's checkup.Short). The full form is never printed in the interface. */
export const short = (a: string | null | undefined) => (!a ? '' : a.length <= 11 ? a : a.slice(0, 4) + '…' + a.slice(-4));

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const d = (iso: string | Date) => (iso instanceof Date ? iso : new Date(iso));
export const hhmm = (iso: string | Date | null | undefined) => {
  if (!iso) return '';
  const t = d(iso);
  return String(t.getUTCHours()).padStart(2, '0') + ':' + String(t.getUTCMinutes()).padStart(2, '0');
};
/** "3 Dec 2026", the date as tables print it. */
export const day = (iso: string | Date | null | undefined) => {
  if (!iso) return '';
  const t = d(iso);
  return t.getUTCDate() + ' ' + MONTHS[t.getUTCMonth()] + ' ' + t.getUTCFullYear();
};
const LONG = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
/** "3 December 2026", the date as sentences print it. A date already in words passes through. */
export const longDay = (iso: string | Date | null | undefined) => {
  if (!iso) return '';
  if (typeof iso === 'string' && !/^\d{4}-\d{2}-\d{2}/.test(iso)) return iso;
  const t = d(iso);
  return t.getUTCDate() + ' ' + LONG[t.getUTCMonth()] + ' ' + t.getUTCFullYear();
};

const isToday = (t: Date, now = new Date()) => t.toISOString().slice(0, 10) === now.toISOString().slice(0, 10);
/** "04:53 today", else "04:53 on 3 Dec 2026". */
export const atTime = (iso: string | Date | null | undefined) => {
  if (!iso) return '';
  const t = d(iso);
  return isToday(t) ? `${hhmm(t)} today` : `${hhmm(t)} on ${day(t)}`;
};
/** "14:06" today, else "3 Dec 2026, 14:06". */
export const when = (iso: string | Date | null | undefined, now = new Date()) => {
  if (!iso) return '';
  const t = d(iso);
  return isToday(t, now) ? hhmm(t) : day(t) + ', ' + hhmm(t);
};

/** A figure rounded to 3 significant figures, for "about" (review 1, row 81): 156,148 is 156,000. */
export const sig3 = (n: number) => {
  if (n === 0) return 0;
  const p = Math.pow(10, Math.max(0, Math.floor(Math.log10(Math.abs(n))) - 2));
  return Math.round(n / p) * p;
};

export const plural = (n: number, one: string, many: string) => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`;
/** Signers counted one way everywhere, as the core's filing.Approvals says it (copy deck, bug 1):
 *  "3 of your 5 signers approved. 3 were needed." done: the fix is approved; otherwise the count so far. */
export function approvals(a: number, signers: number, need: number, done: boolean): string {
  const who = signers > 0 ? `${a} of your ${signers} signers` : plural(a, 'signer', 'signers');
  if (done) return `${who} approved. ${need} ${need === 1 ? 'was' : 'were'} needed.`;
  return `${who} ${a === 1 ? 'has' : 'have'} approved so far. ${need} ${need === 1 ? 'is' : 'are'} needed.`;
}
/** Who may carry out an approved fix: a member Squads gives the execute permission (core: filing.CarryOut). */
export const CARRY_OUT = 'A member who can carry out fixes in Squads can now do it.';

/** Initials for a person's avatar: "Treasury lead" is TL. */
export const initials = (label: string) =>
  label
    .split(/\s+/)
    .filter(Boolean)
    .map((w) => w[0])
    .join('')
    .slice(0, 2)
    .toUpperCase();

/** "every hour", "every 30 minutes": how often the rules are checked. */
/** A rule with no reading yet: when its first check comes, from how often Mandate checks. */
export const firstCheck = (minutes?: number | null) => (!minutes || minutes === 60 ? 'First check within the hour' : minutes % 60 === 0 ? `First check within ${minutes / 60} hours` : `First check within ${minutes} minutes`);
export const every = (minutes: number | null | undefined) => (!minutes || minutes === 60 ? 'every hour' : minutes % 60 === 0 ? `every ${minutes / 60} hours` : `every ${minutes} minutes`);

/** "14:00:03": a fetch time to the second. */
export const hms = (iso: string | Date | null | undefined) => {
  if (!iso) return '';
  const t = d(iso);
  return hhmm(t) + ':' + String(t.getUTCSeconds()).padStart(2, '0');
};

/** A price to the digits it needs: $178.62, $0.9994, $0.23198. */
export const price = (v: number | null | undefined) => (v == null ? '' : '$' + (v >= 10 ? v.toFixed(2) : v >= 0.5 ? v.toFixed(4) : v.toFixed(5)));

/** Where a fact came from, in words. */
export const sourceName: Record<string, string> = { coingecko: 'CoinGecko', solana_rpc: 'Solana', jupiter: 'Jupiter', derived: 'Worked out by Mandate', declared: 'Team setting', standard: 'Published standard', report: 'Published report' };

/** An unknown value: "Not known", never "n/a". */
export const NOT_KNOWN = 'Not known';

/** A figure in days under one day reads in hours, as core/internal/reading.Hours says it:
 *  "about 2 hours", "about 1 hour", "under an hour"; null from one day up, where it stays in days. */
export const hoursOf = (days: number): string | null => {
  if (days < 0 || days >= 1) return null;
  const h = Math.round(days * 24);
  if (days * 24 < 1) return 'under an hour';
  if (h >= 24) return null;
  return h === 1 ? 'about 1 hour' : `about ${h} hours`;
};

/** A reading exactly at its limit (it prints the same as the limit): "Right at your limit: 40.0%, and your limit is 40%",
 *  never "0.0% ... to spare". */
export const atLimit = (now: string, limit: string) => `Right at your limit: ${now}, and your limit is ${limit}`;
