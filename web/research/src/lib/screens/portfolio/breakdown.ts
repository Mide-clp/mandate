/**
 * The book's value by asset (ValueStage's By asset view and its day detail rows). Pure functions over BookDay[]:
 * the bands of the stacked area and the rows of one day. Every figure is the server's (history read with by=asset);
 * nothing here prices anything.
 *
 * Colour follows the asset, never its rank in a window or a lens: the page passes the book's holdings in their own
 * order (largest first, every class), the first six of those own the six shades, and an asset outside them borrows
 * a free shade only while it is in the top six of what is shown. The shades are the chart palette in an order that
 * keeps neighbours apart (blue, green, grey, amber, teal, red); "Other" is the engraved hatch and the unlogged rest
 * a faint wash, so neither competes with a holding.
 */
import type { AssetDay } from '#lib/api';
import type { BookDay } from './query';

export const SHADES = ['var(--chart-5)', 'var(--chart-1)', 'var(--fg-muted)', 'var(--chart-2)', 'var(--chart-4)', 'var(--chart-3)'] as const;
export const TOP = 6;
export const OTHER = 'other';
export const UNLOGGED = 'unlogged';

export type Band = {
  key: string;
  label: string;
  /** 0 to 5 for a holding's shade; 'other' and 'unlogged' for the two rests. */
  shade: number | 'other' | 'unlogged';
  /** One value per point, zero on a day the band held nothing. */
  values: number[];
  /** Subject ids folded into this band (Other only). */
  members?: string[];
};

/** The bands for the days shown, bottom first: the top six by the newest day's value (ties by the largest value in
 *  the window, so a position closed in the window still ranks by what it was), then Other, then the unlogged rest. */
export function bands(days: BookDay[], order: string[] = []): Band[] {
  if (!days.length) return [];
  const label = new Map<string, string>();
  const peak = new Map<string, number>();
  for (const d of days) for (const a of d.assets ?? []) {
    label.set(a.subjectId, a.ticker);
    peak.set(a.subjectId, Math.max(peak.get(a.subjectId) ?? 0, a.value));
  }
  const last = new Map((days[days.length - 1].assets ?? []).map((a) => [a.subjectId, a.value]));
  const ranked = [...label.keys()].sort((a, b) => (last.get(b) ?? 0) - (last.get(a) ?? 0) || (peak.get(b) ?? 0) - (peak.get(a) ?? 0) || label.get(a)!.localeCompare(label.get(b)!));
  const top = ranked.slice(0, TOP);
  const rest = ranked.slice(TOP);

  const owned = new Map<string, number>();
  order.slice(0, SHADES.length).forEach((id, i) => owned.set(id, i));
  const used = new Set(top.filter((id) => owned.has(id)).map((id) => owned.get(id)!));
  const free = SHADES.map((_, i) => i).filter((i) => !used.has(i));
  const shade = new Map<string, number>();
  for (const id of top) shade.set(id, owned.has(id) ? owned.get(id)! : free.shift()!);

  const valueOn = (d: BookDay, id: string) => d.assets?.find((a) => a.subjectId === id)?.value ?? 0;
  const out: Band[] = top.map((id) => ({ key: id, label: label.get(id)!, shade: shade.get(id)!, values: days.map((d) => valueOn(d, id)) }));
  if (rest.length) {
    const set = new Set(rest);
    out.push({ key: OTHER, label: `Other (${rest.length})`, shade: 'other', members: rest,
      values: days.map((d) => (d.assets ?? []).reduce((s, a) => s + (set.has(a.subjectId) ? a.value : 0), 0)) });
  }
  if (days.some((d) => d.unlogged && Math.abs(d.unlogged.value) >= 0.005)) {
    out.push({ key: UNLOGGED, label: 'Not in the log', shade: 'unlogged', values: days.map((d) => d.unlogged?.value ?? 0) });
  }
  return out;
}

export const CASHLIKE = new Set(['cash', 'fx']);

export type Row = {
  key: string;
  ticker: string;
  assetClass: string;
  value: number;
  invested: number;
  /** Share of the day's value, 0 to 1 (0 when the book is worth nothing). */
  share: number;
  gain: number;
  /** Gain against what went in, in percent; null when nothing went in. */
  gainPct: number | null;
  /** The day of the mark used when it is older than the row's day (the price carried forward). */
  lastPriced: string | null;
  /** The band this row is drawn in: its own subject id, 'other', or 'unlogged'. */
  band: string;
};

/** One day's rows: holdings largest first, cash and currency after them, the unlogged rest last. */
export function rows(d: BookDay | null, bandList: Band[] = []): Row[] {
  if (!d) return [];
  const day = d.date.slice(0, 10);
  const other = new Set(bandList.find((b) => b.key === OTHER)?.members ?? []);
  const of = (a: AssetDay): Row => ({
    key: a.subjectId, ticker: a.ticker, assetClass: a.assetClass, value: a.value, invested: a.invested,
    share: d.value > 0 ? a.value / d.value : 0, gain: a.value - a.invested, gainPct: a.invested > 0 ? ((a.value - a.invested) / a.invested) * 100 : null,
    lastPriced: a.assetClass !== 'cash' && a.pricedOn && a.pricedOn < day ? a.pricedOn : null,
    band: other.has(a.subjectId) ? OTHER : a.subjectId,
  });
  const all = [...(d.assets ?? [])].sort((a, b) => b.value - a.value).map(of);
  const out = [...all.filter((r) => !CASHLIKE.has(r.assetClass)), ...all.filter((r) => CASHLIKE.has(r.assetClass))];
  if (d.unlogged && (Math.abs(d.unlogged.value) >= 0.005 || Math.abs(d.unlogged.invested) >= 0.005)) {
    const u = d.unlogged;
    out.push({ key: UNLOGGED, ticker: 'Not in the log', assetClass: UNLOGGED, value: u.value, invested: u.invested,
      share: d.value > 0 ? u.value / d.value : 0, gain: u.value - u.invested, gainPct: u.invested > 0 ? ((u.value - u.invested) / u.invested) * 100 : null,
      lastPriced: null, band: UNLOGGED });
  }
  return out;
}

/** The CSS colour of a band's shade. */
export const shadeOf = (b: Pick<Band, 'shade'>) => (typeof b.shade === 'number' ? SHADES[b.shade] : b.shade === 'other' ? 'var(--fg)' : 'var(--fg-muted)');
