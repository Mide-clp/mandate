/**
 * The asset page's own reads (the asset page redesign, 18 Oct 2026), beside the detail page's: the position across
 * every book with its value held day by day (GET /api/subjects/{id}/position), a stock's fundamentals from the
 * nightly data snapshot (GET /api/subjects/{id}/fundamentals) and the asset's deep dives filtered in the core
 * (GET /api/bundles?subject_id=) and CoinMarketCap's stored profile of a crypto asset (GET /api/subjects/{id}/cmc,
 * migration 0055: tags, one link per kind, contracts by chain). Kept beside the screen so parallel branches never edit #lib/api.
 */
import { api, type Bundle } from '#lib/api';
import type { Reading } from '#lib/screens/portfolio/trade';

const enc = encodeURIComponent;

export type BookPosition = {
  portfolio_id: string; book: string; qty: number; avg_cost: number; invested: number; value: number; pnl: number; pnl_pct: number | null;
  realized: number; weight: number | null; opened_at: string | null; locked_at: string | null; lock_state?: string;
};
export type PositionTrade = { at: string; day: string; portfolio_id: string; book: string; side: 'buy' | 'sell'; qty_delta: number; qty_total: number; price: number | null };
export type PositionBookDay = { portfolio_id: string; qty: number; value: number; invested: number };
/** One day of the value held; priced_on earlier than day means the price was carried forward. */
export type PositionDay = { day: string; qty: number; price: number; priced_on: string; value: number; invested: number; pnl: number; books: PositionBookDay[] };
export type AssetPosition = {
  subject_id: string; held: boolean; qty: number; avg_cost: number; invested: number; value: number; pnl: number; pnl_pct: number | null;
  realized: number; price: number | null; price_as_of: string | null; opened_at: string | null; days_held: number | null;
  books: BookPosition[]; trades: PositionTrade[]; history: PositionDay[]; exit_plan: unknown;
};
export type Fundamental = { key: string; label: string; unit: 'usd' | 'pct' | 'multiple' | 'count' | 'days' | 'word'; value: number | null; word?: string; source?: string; reason?: string };
export type Fundamentals = {
  subject_id: string; as_of: string | null; figures: Fundamental[];
  consensus: { mean: number | null; high: number | null; low: number | null; analysts: number | null; rating?: string } | null;
};

/** What one condition compared: the core's `reading` (core/internal/figures), one type with the book's (portfolio/trade). */
export type ConditionReading = Reading;

export const getPosition = (id: string) => api.get<AssetPosition>(`/api/subjects/${enc(id)}/position`);
export const getFundamentals = (id: string) => api.get<Fundamentals>(`/api/subjects/${enc(id)}/fundamentals`);
export const listAssetDives = (id: string) => api.get<Bundle[]>(`/api/bundles?subject_id=${enc(id)}`);

/** One of a coin's CoinMarketCap tags with its group (CATEGORY, PLATFORM, ...). */
export type CmcTag = { slug: string; name?: string; group?: string };
export type CmcLink = { kind: string; label: string; url: string };
export type CmcProfile = {
  cmc_id: number; slug: string; name: string; symbol: string; description?: string; tags: CmcTag[]; category?: string;
  links: CmcLink[]; contracts: { chain: string; address: string }[]; date_added: string | null; date_launched: string | null;
  notice?: string; claims: string; fetched_at: string;
};
/** GET /api/subjects/{id}/cmc: the match, the stored profile (null until the weekly read) and the newest quote's day. */
export type CmcView = {
  subject_id: string; cmc_id: number | null; slug: string | null; url?: string; source?: string; profile: CmcProfile | null;
  quote: { day: string } | null; history_days: number;
};
export const getCmc = (id: string) => api.get<CmcView>(`/api/subjects/${enc(id)}/cmc`);
