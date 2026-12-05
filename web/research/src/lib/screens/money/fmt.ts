/** Figures that are not ledger money: the portfolio's float dollars and percentages (no toFixed, no Intl outside money.ts). */
const group = (n: number) => String(Math.trunc(n)).replace(/\B(?=(\d{3})+(?!\d))/g, ',');
/** "$26,941" at or above $1,000, "$812.40" below; signed when asked. */
export function dollars(v: number | null | undefined, signed = false): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  const sign = v < 0 ? '-' : signed ? '+' : '';
  const a = Math.abs(v);
  if (a >= 1000) return `${sign}$${group(Math.round(a))}`;
  const cents = Math.round(a * 100);
  return `${sign}$${Math.trunc(cents / 100)}.${String(cents % 100).padStart(2, '0')}`;
}
/** "+20.1%" with one decimal. */
export function pct(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  const t = Math.round(Math.abs(v) * 10);
  return `${v < 0 ? '-' : '+'}${Math.trunc(t / 10)}.${t % 10}%`;
}
/** Token counts with units: 35652 is "35.7k", 4480 "4.5k", 900 "900". */
export function tokens(n: number | null | undefined): string | null {
  if (n === null || n === undefined) return null;
  if (n >= 1_000_000) { const t = Math.round(n / 100_000); return `${Math.trunc(t / 10)}.${t % 10}M`; }
  if (n >= 1000) { const t = Math.round(n / 100); return t % 10 === 0 || n >= 100_000 ? `${Math.round(n / 1000)}k` : `${Math.trunc(t / 10)}.${t % 10}k`; }
  return String(n);
}
