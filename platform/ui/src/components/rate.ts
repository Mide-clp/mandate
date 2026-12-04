// The one rule for printing a rate, the same as go/rate: k of n with its 90% Wilson range, or no figure while
// the sample is under its minimum (PLAN rules 7 and 11). A server that already sends a go/rate Share passes it
// straight through; otherwise share(k, n, min) works it out here.

export const Z90 = 1.6449;
export const MIN_SAMPLE = 30;

export type Share = { k: number; n: number; min?: number; value: number | null; lo: number | null; hi: number | null; reason?: string };
export type RateState = 'none' | 'counts' | 'rate';

export function wilson(k: number, n: number, z = Z90): [number, number] {
  if (n <= 0) return [0, 1];
  const kk = Math.max(0, Math.min(n, k));
  const p = kk / n;
  const den = 1 + (z * z) / n;
  const mid = p + (z * z) / (2 * n);
  const half = z * Math.sqrt((p * (1 - p)) / n + (z * z) / (4 * n * n));
  return [Math.max(0, (mid - half) / den), Math.min(1, (mid + half) / den)];
}

export function share(k: number, n: number, min = MIN_SAMPLE): Share {
  const m = Math.max(1, min);
  if (n <= 0) return { k, n, min: m, value: null, lo: null, hi: null, reason: 'none yet' };
  if (n < m) return { k, n, min: m, value: null, lo: null, hi: null, reason: 'too few' };
  const [lo, hi] = wilson(k, n);
  return { k, n, min: m, value: k / n, lo, hi };
}

export function stateOf(s: Share): RateState {
  return s.n <= 0 ? 'none' : s.value === null || s.value === undefined ? 'counts' : 'rate';
}

/** "2.3%", "9.6%", "48%": one decimal under 10%, whole from 10%. */
export function pct(v: number): string {
  if (v <= 0) return '0%';
  if (v >= 1) return '100%';
  const p = v * 100;
  if (p < 10) {
    const r = Math.round(p * 10) / 10;
    if (r < 0.1) return 'under 0.1%';
    if (r < 10) return `${r.toFixed(1)}%`;
  }
  const r = Math.round(p);
  return r >= 100 ? 'over 99%' : `${r}%`;
}

const nf = new Intl.NumberFormat('en-GB');
export const count = (x: number) => nf.format(x);

/** "4 Dec 2026" from "2026-12-04", an ISO time or a Date, in UTC. */
export function dayWords(d: string | Date): string {
  const t = typeof d === 'string' ? new Date(d.length === 10 ? `${d}T00:00:00Z` : d) : d;
  if (Number.isNaN(t.getTime())) return String(d);
  return t.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });
}
