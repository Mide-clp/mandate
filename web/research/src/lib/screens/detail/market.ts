/**
 * The asset page's market words and figures: which figures an asset of each kind shows,
 * in what order, and the words for a move, a range and a source. Built from GET /api/subjects/{id}/market and the
 * finding (holders come from the safety check); the components only place them. A figure no source gave is left
 * out of the list and named once in `missing`, so no row ever reads n/a.
 */
import { price, pct, usdShort } from '#lib/screens/watchlist/words';
import type { SubjectMarket, SubjectFinding, MarketRange, MarketPoint } from './api';

export type Dir = 'up' | 'down' | 'flat';
export type Fact = { key: string; label: string; value: string; sub?: string; dir?: Dir };

export const RANGE_WORD: Record<MarketRange, string> = { '24h': '24 hours', '7d': '7 days', '30d': '30 days', '90d': '90 days' };
export const RANGE_SHORT: Record<MarketRange, string> = { '24h': '24H', '7d': '7D', '30d': '30D', '90d': '90D' };
export const ALL_RANGES: MarketRange[] = ['24h', '7d', '30d', '90d'];

export const dirOf = (v: number | null | undefined): Dir => (v === null || v === undefined || Math.abs(v) < 0.05 ? 'flat' : v > 0 ? 'up' : 'down');
/** A move in words for screen readers and captions: "up 3.2%", "down 12.0%", "flat". */
export function moveWords(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'no change known';
  const d = dirOf(v);
  return d === 'flat' ? 'flat' : `${d} ${pct(Math.abs(v)).replace(/^\+/, '')}`;
}
export const usd = (v: number | null | undefined) => usdShort(v ?? null).replace(/K$/, 'k');
export const priceText = (v: number | null | undefined) => price(v ?? null);
/** The primary metric's figure: a price, or TVL for a protocol. */
export const primaryText = (m: Pick<SubjectMarket, 'primary'>, v: number | null | undefined) => (m.primary === 'tvl' ? usd(v) : priceText(v));
export const primaryWord = (m: Pick<SubjectMarket, 'primary'>) => (m.primary === 'tvl' ? 'TVL' : 'Price');

/** The default range: the shortest one the data covers that is at least a week, else the first offered. */
export function defaultRange(m: Pick<SubjectMarket, 'ranges' | 'covered'> | null): MarketRange | null {
  if (!m?.ranges.length) return null;
  return (m.ranges.find((r) => r === '30d' && m.covered[r]) ?? m.ranges.find((r) => r === '7d') ?? m.ranges[0]) as MarketRange;
}

/** Days a series spans, for a range the data does not fully cover: "3 days of data". */
export function spanWords(pts: MarketPoint[] | undefined): string {
  if (!pts || pts.length < 2) return '';
  const h = (pts[pts.length - 1].t - pts[0].t) / 3_600_000;
  if (h < 48) return `${Math.max(1, Math.round(h))} hours of data`;
  return `${Math.round(h / 24)} days of data`;
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const pad = (n: number) => String(n).padStart(2, '0');
/** An axis or readout time: the clock for a day's line, the date otherwise (UTC, as every record on the console). */
export function tickText(t: number, range: MarketRange): string {
  const d = new Date(t);
  return range === '24h' ? `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}` : `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
}
export function readoutTime(t: number, range: MarketRange): string {
  const d = new Date(t);
  const day = `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
  return range === '24h' || range === '7d' ? `${day}, ${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())} UTC` : day;
}

/** "CoinGecko, 15:56 UTC" or "DefiLlama, 12 Oct": where the figures came from and when. */
export function sourceLine(m: SubjectMarket): string {
  const parts = [m.source || 'no source'];
  if (m.as_of) {
    const d = new Date(m.as_of);
    const today = new Date().toISOString().slice(0, 10) === d.toISOString().slice(0, 10);
    parts.push(today ? `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())} UTC` : `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`);
  }
  return parts.join(', ');
}

/** Holders and the top 10 share, from the safety check (no market source reads them for free). */
function holderFacts(f: SubjectFinding | null): Fact[] {
  const c = f?.checks;
  const out: Fact[] = [];
  if (c?.holders) out.push({ key: 'holders', label: 'Holders', value: Math.round(c.holders).toLocaleString('en-US'), sub: 'at the safety check' });
  if (c?.top10_pct) out.push({ key: 'top10', label: 'Top 10 wallets hold', value: `${c.top10_pct.toFixed(1)}%`, sub: 'at the safety check' });
  return out;
}

function changeFact(m: SubjectMarket): Fact | null {
  const rs = ALL_RANGES.filter((r) => m.change_pct[r] !== null && m.change_pct[r] !== undefined);
  if (!rs.length) return null;
  const head = rs.includes('24h') ? '24h' : rs[0];
  const v = m.change_pct[head] as number;
  return {
    key: 'change', label: m.primary === 'tvl' ? `TVL, ${RANGE_SHORT[head].toLowerCase()}` : `Change, ${RANGE_SHORT[head].toLowerCase()}`, value: pct(v), dir: dirOf(v),
    sub: rs.filter((r) => r !== head).map((r) => `${RANGE_SHORT[r].toLowerCase()} ${pct(m.change_pct[r] as number)}`).join(' · ') || undefined,
  };
}

/**
 * A coin's CoinGecko categories, said as CoinGecko's, once, under the figures: the header's chips are the mandate's
 * labels, not these. (A protocol's one DefiLlama category is a figure row instead.) Null when there are none.
 */
export function sourceCategories(m: SubjectMarket | null): { label: string; text: string } | null {
  if (!m || (m.family || m.kind) !== 'coin') return null;
  const all = m.categories?.length ? m.categories : m.category ? [m.category] : [];
  if (!all.length) return null;
  return { label: all.length > 1 ? 'CoinGecko categories' : 'CoinGecko category', text: all.slice(0, 6).join(', ') + (all.length > 6 ? ` and ${all.length - 6} more` : '') };
}

/**
 * The figures beside the chart, in the order a reader of CoinGecko, Messari or Koyfin expects for that kind: size
 * first (market cap, or TVL), then trading (volume, liquidity), then the move, then who holds it.
 */
export function factsFor(m: SubjectMarket | null, f: SubjectFinding | null): { rows: Fact[]; missing: string[] } {
  if (!m) return { rows: [], missing: [] };
  const kind = m.family || m.kind;
  const rows: Fact[] = [];
  const missing: string[] = [];
  const add = (key: string, label: string, v: number | null | undefined, value: (x: number) => string, sub?: (x: number) => string | undefined) => {
    if (v === null || v === undefined || !Number.isFinite(v) || v === 0) { missing.push(/^[A-Z0-9]+$/.test(label) ? label : label.toLowerCase()); return; }
    rows.push({ key, label, value: value(v), sub: sub?.(v) });
  };
  const ch = changeFact(m);
  const cap = m.market_cap_usd;
  if (kind === 'protocol') {
    add('tvl', 'TVL', m.tvl_usd, usd, () => 'total value locked, DefiLlama');
    add('fees24', 'Fees, 24h', m.fees_24h_usd, usd);
    add('fees30', 'Fees, 30 days', m.fees_30d_usd, usd, (x) => (m.tvl_usd ? `${((x * 12) / m.tvl_usd * 100).toFixed(1)}% of TVL a year` : undefined));
    if (ch) rows.push(ch);
    add('mcap', 'Market cap', cap, usd, (x) => (m.tvl_usd ? `${(x / m.tvl_usd).toFixed(2)}x TVL` : undefined));
    add('price', 'Token price', m.price_usd, priceText);
    if (m.category) rows.push({ key: 'category', label: 'DefiLlama category', value: m.category, sub: m.chains?.length ? m.chains.slice(0, 4).join(', ') + (m.chains.length > 4 ? ` and ${m.chains.length - 4} more` : '') : undefined });
  } else if (kind === 'stock') {
    if (ch) rows.push(ch);
    if (m.low_52w_usd && m.high_52w_usd) rows.push({ key: '52w', label: '52-week range', value: `${priceText(m.low_52w_usd)} to ${priceText(m.high_52w_usd)}`,
      sub: m.price_usd ? `${pct(((m.price_usd - m.high_52w_usd) / m.high_52w_usd) * 100)} from the high` : undefined });
    else missing.push('52-week range');
    add('vol', 'Dollar volume (24h)', m.volume_24h_usd, usd, () => 'shares times price');
  } else if (kind === 'token') {
    add('liq', 'Liquidity', m.liquidity_usd, usd, () => (m.dex ? `deepest pool on ${m.dex}` : undefined));
    add('mcap', 'Market cap', cap, usd);
    add('fdv', 'FDV', m.fdv_usd, usd);
    add('vol', 'Volume (24h)', m.volume_24h_usd, usd, (x) => (m.liquidity_usd ? `${(x / m.liquidity_usd).toFixed(2)}x liquidity` : undefined));
    if (ch) rows.push(ch);
    rows.push(...holderFacts(f));
  } else {
    add('mcap', 'Market cap', cap, usd, () => (m.rank ? `rank ${m.rank}` : undefined));
    add('fdv', 'FDV', m.fdv_usd, usd, (x) => (cap ? `${(cap / x * 100).toFixed(0)}% of supply trading` : undefined));
    add('vol', 'Volume (24h)', m.volume_24h_usd, usd, (x) => (cap ? `${(x / cap * 100).toFixed(1)}% of market cap` : undefined));
    if (m.liquidity_usd) add('liq', 'Liquidity', m.liquidity_usd, usd);
    if (ch) rows.push(ch);
    if (m.ath_usd && m.price_usd) rows.push({ key: 'ath', label: 'All-time high', value: priceText(m.ath_usd), sub: `${pct(((m.price_usd - m.ath_usd) / m.ath_usd) * 100)} from it` });
    rows.push(...holderFacts(f));
  }
  return { rows, missing };
}

/** The change across one range's line, from its first point to its last. */
export function lineChange(pts: MarketPoint[] | undefined): number | null {
  if (!pts || pts.length < 2 || !pts[0].v) return null;
  return (pts[pts.length - 1].v / pts[0].v - 1) * 100;
}
