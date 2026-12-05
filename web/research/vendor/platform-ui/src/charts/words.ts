/**
 * Default words for the charts (platform/ui): every chart takes a formatter prop so a console prints
 * its own units (SOL, or the research console's dollars); these are the defaults. Hyphen-minus for
 * negatives, n/a for unknown, no dashes.
 */
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const ok = (v: number | null | undefined): v is number => v !== null && v !== undefined && Number.isFinite(v);

/** A price: two decimals at or above 1, four significant figures below ($0.00002574 keeps its digits). */
export function price(v: number | null | undefined, unit = '$'): string {
  if (!ok(v)) return 'not known';
  const pre = unit === '$' ? '$' : '';
  const post = unit === '$' ? '' : ` ${unit}`;
  if (v === 0) return `${pre}0.00${post}`;
  const sign = v < 0 ? '-' : '';
  const a = Math.abs(v);
  if (a >= 1) return `${sign}${pre}${a.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}${post}`;
  const n = Number(a.toPrecision(4));
  const digits = Math.max(0, -Math.floor(Math.log10(n)) + 3);
  return `${sign}${pre}${n.toFixed(Math.min(12, digits)).replace(/(\.\d*?[1-9])0+$/, '$1').replace(/\.0+$/, '')}${post}`;
}

/** Whole dollars grouped ("$26,941"), cents below 1,000 ("$812.40"); signed when asked. */
export function dollars(v: number | null | undefined, signed = false): string {
  if (!ok(v)) return 'not known';
  const sign = v < 0 ? '-' : signed ? '+' : '';
  const a = Math.abs(v);
  if (a >= 1000) return `${sign}$${Math.round(a).toLocaleString('en-US')}`;
  return `${sign}$${a.toFixed(2)}`;
}

/** SOL to three decimals ("0.042 SOL"), signed when asked. */
export function sol(v: number | null | undefined, signed = false): string {
  if (!ok(v)) return 'not known';
  const sign = v < 0 ? '-' : signed && v > 0 ? '+' : '';
  return `${sign}${Math.abs(v).toFixed(3)} SOL`;
}

/** A move with its sign and one decimal: +67.1%, -46.5%. */
export function pct(v: number | null | undefined): string {
  if (!ok(v)) return 'not known';
  const a = Math.abs(v);
  const body = a >= 1000 ? Math.round(a).toLocaleString('en-US') : a.toFixed(1);
  return `${v > 0.05 ? '+' : v < -0.05 ? '-' : ''}${body}%`;
}

/** "14 Sep" (UTC) from a time in ms or an ISO string. */
export function shortDay(t: number | string): string {
  const d = new Date(typeof t === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(t) ? `${t}T00:00:00Z` : t);
  return Number.isNaN(d.getTime()) ? 'not known' : `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
}

/** "Sun 14 Sep" (UTC), with the year when it is not this year. */
export function day(t: number | string, now = Date.now()): string {
  const d = new Date(typeof t === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(t) ? `${t}T00:00:00Z` : t);
  if (Number.isNaN(d.getTime())) return 'not known';
  const y = d.getUTCFullYear() === new Date(now).getUTCFullYear() ? '' : ` ${d.getUTCFullYear()}`;
  return `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}${y}`;
}

/** "14:02" (UTC). */
export function clockTime(t: number | string): string {
  const d = new Date(t);
  if (Number.isNaN(d.getTime())) return 'not known';
  return `${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')}`;
}
