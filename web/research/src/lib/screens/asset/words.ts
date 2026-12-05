/**
 * The asset page's words and small figures (pure). Sentences that state a judgement come from the core (state lines,
 * the verdict line, the reading words); this file formats numbers and dates, maps a condition to its row, and picks
 * which first section a state leads with.
 */
import type { ConditionReading, AssetPosition } from './api';

export type CondState = 'intact' | 'at_risk' | 'broken' | 'cannot' | 'unchecked' | 'faulty';
/** One condition as the table draws it: its own sentence, its state and, once the core sends it, its reading. */
export type ConditionRow = {
  id: string; claim: string; severity: 'fatal' | 'structural' | 'watch' | string; kind: 'hard' | 'soft' | string;
  state: CondState; stateLine: string; op: string; cadence?: string; reading: ConditionReading | null; faultyReason?: string;
};
/** The one state set on every screen: Intact, At risk, Broken (and Cannot be checked). */
export const STATE_WORD: Record<CondState, string> = {
  intact: 'Intact', at_risk: 'At risk', broken: 'Broken', cannot: 'Cannot be checked', unchecked: 'Not checked yet', faulty: 'Faulty',
};
export const STATE_TONE: Record<CondState, 'ok' | 'warn' | 'danger' | 'neutral'> = {
  intact: 'ok', at_risk: 'warn', broken: 'danger', cannot: 'neutral', unchecked: 'neutral', faulty: 'neutral',
};
export const SEVERITY_WORD: Record<string, string> = { fatal: 'Must hold', structural: 'Structural', watch: 'Watch' };

type AnyPredicate = {
  predicate_id: string; claim: string; severity: string; kind: string; state: string; state_line?: string; op?: string | null;
  cadence?: string; last_checked_at?: string | null; reading?: ConditionReading | null; faulty_reason?: string;
};
/** A thesis or lock condition from the API as a table row; `reading` is read as sent (fix/thesis-figures). */
export function conditionRow(p: AnyPredicate): ConditionRow {
  const s = p.state;
  const state: CondState = s === 'faulty' ? 'faulty' : s === 'broken' || s === 'breached' ? 'broken' : s === 'tripping' ? 'at_risk'
    : s === 'unevaluable' ? 'cannot' : !p.last_checked_at ? 'unchecked' : 'intact';
  return {
    id: p.predicate_id, claim: p.claim.replace(/\.$/, ''), severity: p.severity, kind: p.kind, state, stateLine: p.state_line || STATE_WORD[state],
    op: p.op ?? '', cadence: p.cadence, reading: p.reading ?? null, faultyReason: p.faulty_reason,
  };
}
/** Worst first: broken, at risk, then the rest in their own order. */
export const RANK: Record<CondState, number> = { broken: 0, at_risk: 1, faulty: 2, cannot: 3, unchecked: 4, intact: 5 };
export const byUrgency = (rows: ConditionRow[]) => rows.map((r, i) => ({ r, i })).sort((a, b) => RANK[a.r.state] - RANK[b.r.state] || a.i - b.i).map((x) => x.r);

/** Which side of the bar fails the rule: lt and lte break below it, gt and gte above it. */
export const failsBelow = (op: string) => op === 'lt' || op === 'lte';
export const failsAbove = (op: string) => op === 'gt' || op === 'gte';

/** A reading in its unit, short: $347.5M, 24.0%, 1.11x, 0.004171. */
export function unitText(v: number | null | undefined, unit: string): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  const u = (unit || '').toLowerCase();
  if (u === 'usd' || u === '$') return money(v);
  if (u === 'pct' || u === 'percent' || u === '%' || u === 'pct_change') return `${trim(v, 1)}%`;
  if (u === 'ratio' || u === 'multiple' || u === 'x') return `${trim(v, 2)}x`;
  if (u === 'boolean') return v ? 'yes' : 'no';
  return trim(v, Math.abs(v) < 1 ? 4 : 2);
}
const trim = (v: number, d: number) => {
  const s = Math.abs(v) >= 1000 ? Math.round(v).toLocaleString('en-US') : v.toFixed(d);
  return s.includes('.') ? s.replace(/0+$/, '').replace(/\.$/, '') : s;
};
/** Money, short for big amounts and exact enough for small prices: $347.5M, $830.89, $0.004171. */
export function money(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  const a = Math.abs(v), sign = v < 0 ? '-' : '';
  if (a >= 1e12) return `${sign}$${trim(a / 1e12, 2)}T`;
  if (a >= 1e9) return `${sign}$${trim(a / 1e9, 2)}B`;
  if (a >= 1e6) return `${sign}$${trim(a / 1e6, 1)}M`;
  if (a >= 1e4) return `${sign}$${trim(a / 1e3, 1)}k`;
  if (a >= 1) return `${sign}$${a.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
  if (a === 0) return '$0';
  return `${sign}$${a.toPrecision(4).replace(/0+$/, '')}`;
}
/** A signed change: +$12.40, -$68.51. */
export const signedMoney = (v: number) => `${v > 0 ? '+' : v < 0 ? '-' : ''}${money(Math.abs(v))}`;
/** A signed percent: +19.2%, -7.6%. */
export const signedPct = (v: number | null | undefined, d = 1) =>
  v === null || v === undefined || !Number.isFinite(v) ? 'not known' : `${v > 0 ? '+' : v < 0 ? '-' : ''}${Math.abs(v).toFixed(d)}%`;
/** A quantity: 199,204 or 12.5. */
export const qtyText = (v: number) => (Math.abs(v) >= 100 ? Math.round(v).toLocaleString('en-US') : trim(v, 4));
export const dir = (v: number | null | undefined) => (v === null || v === undefined || Math.abs(v) < 0.05 ? 'flat' : v > 0 ? 'up' : 'down');

const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
/** "15 Oct" from an ISO time or a YYYY-MM-DD day. */
export function dayText(iso: string | null | undefined): string {
  if (!iso) return '';
  const d = new Date(iso.length === 10 ? `${iso}T12:00:00Z` : iso);
  return Number.isNaN(d.getTime()) ? '' : `${d.getUTCDate()} ${MON[d.getUTCMonth()]}`;
}
/** "Sun 18 Oct, 21:30 UTC" */
export function whenText(iso: string | null | undefined): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const wd = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'][d.getUTCDay()];
  return `${wd} ${dayText(iso)}, ${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')} UTC`;
}

/** The four states the first section adapts to (Direction A takes Direction C's state-aware top). */
export type Lead = 'held' | 'watchlist' | 'idea' | 'passed';
export function leadFor(status: string | undefined, position: Pick<AssetPosition, 'held'> | null | undefined): Lead {
  if (position?.held || status === 'position') return 'held';
  if (status === 'vetoed' || status === 'dropped') return 'passed';
  if (status === 'watchlist' || status === 'promoted' || status === 'researched' || status === 'exited') return 'watchlist';
  return 'idea';
}

/** The relative call in the sell-side scale: Outperform, Market perform, Underperform, against a benchmark. */
export function relativeCall(direction: string | null | undefined, benchmark: string | null | undefined): string | null {
  const b = (benchmark || 'BTC').toUpperCase();
  const d = (direction || '').toLowerCase();
  if (d === 'undervalued' || d === 'outperform' || d === 'up' || d === 'beat') return `Outperform vs ${b}`;
  if (d === 'overvalued' || d === 'underperform' || d === 'down' || d === 'trail') return `Underperform vs ${b}`;
  if (d === 'neutral' || d === 'market_perform' || d === 'flat' || d === 'with') return `Market perform vs ${b}`;
  return null;
}
/** Confidence low (30%): low under 45%, medium 45 to 69%, high 70% and up. */
export function confidence(p: number | null | undefined): { word: string; pct: number } | null {
  if (p === null || p === undefined || !Number.isFinite(p)) return null;
  const pct = Math.round((p <= 1 ? p * 100 : p));
  return { word: pct < 45 ? 'low' : pct < 70 ? 'medium' : 'high', pct };
}
export const cap = (s: string | null | undefined) => (s ? s[0].toUpperCase() + s.slice(1).replace(/_/g, ' ') : '');
