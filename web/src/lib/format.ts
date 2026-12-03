// How Mandate prints numbers, money, times and addresses. Times are UTC, as the core writes them.

export const usd = (n: number | null | undefined) => (n == null ? '' : '$' + Math.round(n).toLocaleString('en-US'));
export const usd2 = (n: number | null | undefined) => (n == null ? '' : '$' + n.toFixed(2));
export const num = (n: number | null | undefined) => (n == null ? '' : Math.round(n).toLocaleString('en-US'));
export const pct = (share: number | null | undefined, digits = 1) => (share == null ? '' : (share * 100).toFixed(digits) + '%');

/** An address in its short form, Abc1...xYz2. The full form is never printed in the interface. */
export const short = (a: string | null | undefined) => (!a ? '' : a.length <= 11 ? a : a.slice(0, 4) + '...' + a.slice(-4));

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const d = (iso: string | Date) => (iso instanceof Date ? iso : new Date(iso));
export const hhmm = (iso: string | Date | null | undefined) => {
  if (!iso) return '';
  const t = d(iso);
  return String(t.getUTCHours()).padStart(2, '0') + ':' + String(t.getUTCMinutes()).padStart(2, '0');
};
export const day = (iso: string | Date | null | undefined) => {
  if (!iso) return '';
  const t = d(iso);
  return t.getUTCDate() + ' ' + MONTHS[t.getUTCMonth()];
};
/** "14:06" today, else "3 Dec 14:06". */
export const when = (iso: string | Date | null | undefined, now = new Date()) => {
  if (!iso) return '';
  const t = d(iso);
  return t.toISOString().slice(0, 10) === now.toISOString().slice(0, 10) ? hhmm(t) : day(t) + ' ' + hhmm(t);
};

export const plural = (n: number, one: string, many: string) => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`;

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
export const sourceName: Record<string, string> = { coingecko: 'CoinGecko API', solana_rpc: 'Solana', jupiter: 'Jupiter', derived: 'Worked out by code', declared: 'Team setting' };
