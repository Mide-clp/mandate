/**
 * A synthetic book history read by asset, for the breakdown story and its Playwright spec. Placeholder names only.
 * Ten holdings over `n` days ending on `end`: eight that move, one closed partway through the window, a stock that
 * is not priced at weekends (its price carries forward), a currency and cash. Every day's rows add up to the day.
 */
import type { AssetDay, PortfolioPoint } from '#lib/api';

type Spec = { id: string; ticker: string; cls: string; qty: number; p0: number; drift: number; wave: number; open?: number; close?: number; weekdays?: boolean };

export const SAMPLE_ASSETS: Spec[] = [
  { id: 'a0000000-0000-4000-8000-000000000001', ticker: '[Coin A]', cls: 'crypto', qty: 40, p0: 60, drift: 0.006, wave: 0.05 },
  { id: 'a0000000-0000-4000-8000-000000000002', ticker: '[Coin B]', cls: 'crypto', qty: 900, p0: 1.4, drift: 0.004, wave: 0.08 },
  { id: 'a0000000-0000-4000-8000-000000000003', ticker: '[Stock C]', cls: 'stock', qty: 12, p0: 80, drift: 0.002, wave: 0.03, weekdays: true },
  { id: 'a0000000-0000-4000-8000-000000000004', ticker: '[Coin D]', cls: 'crypto', qty: 5000, p0: 0.12, drift: -0.003, wave: 0.1, close: 38 },
  { id: 'a0000000-0000-4000-8000-000000000005', ticker: '[Coin E]', cls: 'crypto', qty: 30, p0: 18, drift: 0.008, wave: 0.06, open: 10 },
  { id: 'a0000000-0000-4000-8000-000000000006', ticker: '[Stock F]', cls: 'stock', qty: 20, p0: 22, drift: 0.001, wave: 0.02, weekdays: true },
  { id: 'a0000000-0000-4000-8000-000000000007', ticker: '[Coin G]', cls: 'crypto', qty: 2000, p0: 0.15, drift: 0.002, wave: 0.12 },
  { id: 'a0000000-0000-4000-8000-000000000008', ticker: '[Coin H]', cls: 'crypto', qty: 100, p0: 2.2, drift: -0.001, wave: 0.04, open: 20 },
  { id: 'a0000000-0000-4000-8000-000000000009', ticker: '[Currency X]', cls: 'fx', qty: 500000, p0: 0.0007, drift: 0.0002, wave: 0.01 },
  { id: 'a0000000-0000-4000-8000-00000000000a', ticker: '[Cash]', cls: 'cash', qty: 400, p0: 1, drift: 0, wave: 0 },
];

const iso = (t: number) => new Date(t).toISOString().slice(0, 10);

/** The history as GET /api/portfolio/history?by=asset answers it; `only` keeps one asset class (the lens). */
export function sampleHistory(n = 60, end = '2026-10-11', only: string | null = null, specs: Spec[] = SAMPLE_ASSETS): PortfolioPoint[] {
  const last = Date.parse(`${end}T00:00:00Z`);
  const out: PortfolioPoint[] = [];
  const priced = new Map<string, { p: number; on: string }>();
  for (let i = 0; i < n; i++) {
    const t = last - (n - 1 - i) * 86_400_000;
    const date = iso(t);
    const weekend = [0, 6].includes(new Date(t).getUTCDay());
    const assets: AssetDay[] = [];
    for (const s of specs) {
      if (only && s.cls !== only) continue;
      const fresh = s.p0 * (1 + s.drift * i + s.wave * Math.sin(i / 4 + s.qty));
      if (!(s.weekdays && weekend) || !priced.has(s.id)) priced.set(s.id, { p: fresh, on: date });
      if ((s.open ?? 0) > i || (s.close !== undefined && i >= s.close)) continue;
      const { p, on } = priced.get(s.id)!;
      const invested = s.qty * s.p0;
      assets.push({ subjectId: s.id, ticker: s.ticker, assetClass: s.cls, qty: s.qty, price: p, pricedOn: on, value: s.qty * p, invested });
    }
    assets.sort((a, b) => b.value - a.value);
    const value = assets.reduce((x, a) => x + a.value, 0);
    const invested = assets.reduce((x, a) => x + a.invested, 0);
    out.push({ date, value, invested, pnl: value - invested, pnlPercent: invested ? ((value - invested) / invested) * 100 : 0, assets });
  }
  return out;
}
