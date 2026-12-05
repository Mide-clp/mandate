/**
 * The Portfolio screen's words and figure formats (component-plain-language). Kept terms: "on paper" for unrealised
 * gain (still open, moves with prices), "banked" for realised gain (locked in by selling), "put in" for invested.
 * Float dollars and percents reuse Money's formatters; prices, quantities and dates live here.
 */
import type { PortfolioHolding } from '#lib/api';
export { dollars, pct } from '#lib/screens/money/fmt';

const group = (s: string) => s.replace(/\B(?=(\d{3})+(?!\d))/g, ',');

/** A unit price: two decimals from $1, four from a cent, and significant digits below that ($0.000755). */
export function price(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  const a = Math.abs(v);
  if (a >= 1000) return `$${group(String(Math.round(a)))}`;
  if (a >= 1) return `$${a.toFixed(2)}`;
  if (a >= 0.01) return `$${a.toFixed(4)}`;
  if (a === 0) return '$0';
  return `$${a.toPrecision(3)}`;
}

/** A quantity: whole thousands grouped, up to four decimals under 1,000, trailing zeros dropped. */
export function qty(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  const a = Math.abs(v);
  const s = a >= 1000 ? String(Math.round(a)) : a >= 1 ? a.toFixed(4).replace(/\.?0+$/, '') : a.toPrecision(4).replace(/\.?0+$/, '');
  const [i, f] = s.split('.');
  return `${v < 0 ? '-' : ''}${group(i)}${f ? `.${f}` : ''}`;
}

/** "11 Oct" (UTC), with the year when it is not this year. */
export function day(iso: string): string {
  const d = new Date(iso);
  const sameYear = d.getUTCFullYear() === new Date().getUTCFullYear();
  return d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', ...(sameYear ? {} : { year: 'numeric' }), timeZone: 'UTC' });
}
/** "Sun 11 Oct 2026". */
export const longDay = (iso: string) => new Date(iso).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });
/** "05:25 UTC". */
export const clock = (iso: string) => `${new Date(iso).toISOString().slice(11, 16)} UTC`;

export const KIND: Record<string, string> = { crypto: 'Crypto', stock: 'Stock', fx: 'Currency', cash: 'Cash' };

/** A currency is quoted the way people say it: "$1 = 1,328 NGN". */
export function rate(h: Pick<PortfolioHolding, 'current_price' | 'ticker'>): string {
  const inv = h.current_price ? 1 / h.current_price : 0;
  if (!inv) return 'no rate yet';
  return `$1 = ${inv >= 100 ? group(String(Math.round(inv))) : inv.toFixed(4)} ${h.ticker}`;
}

/** "+10 at $92.61" or "-2.5 at $101.20" for a log line. */
export function change(delta: number, at: number | null): string {
  return `${delta < 0 ? '-' : '+'}${qty(Math.abs(delta))} at ${price(at)}`;
}

export const up = (v: number | null | undefined) => (v ?? 0) >= 0;
