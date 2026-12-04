// How a rule reads on screen: its kind (at most, at least), whether a value is outside its limit, its figures in
// the table's short form, its status, and the order the RulesTable sorts by. Built from GET /api/policy's lines.
import type { Line } from '$lib/types';
import { hhmm, hoursOf, atLimit } from '$lib/format';
import { plain, ruleName } from '$lib/words';

export type RuleState = 'breach' | 'tripping' | 'unchecked' | 'holds';
export const stateOf = (l: Line): RuleState => (l.state === 'breached' ? 'breach' : l.state === 'tripping' ? 'tripping' : l.state === 'holding' ? 'holds' : 'unchecked');
export const ceiling = (l: Line) => l.op === 'lte' || l.op === 'lt' || l.op === 'eq';
export const bad = (l: Line, v: number) => (l.op === 'eq' ? v !== l.threshold : ceiling(l) ? (l.op === 'lt' ? v >= l.threshold : v > l.threshold) : l.op === 'gt' ? v <= l.threshold : v < l.threshold);
export const reading = (l: Line) => l.reading?.value ?? null;

/** A figure in the rule's unit (review 1, finding 9): a reading against a percent limit always has one decimal
 *  ("52.0%"), a limit or a scale tick may be whole ("40%"); months and days are spelled out; a count of none reads
 *  "None found" as a reading and "None allowed" as a limit. `as` says which the figure is. A scale tick drops the
 *  unit word (the end tick carries it: 0, 9, 18 months). */
export function fmtv(l: Pick<Line, 'unit'>, v: number | null | undefined, _long = false, as: 'reading' | 'limit' | 'scale' | 'spare' = 'reading') {
  if (v == null) return '';
  if (l.unit === 'share') {
    const p = v * 100;
    return (as !== 'reading' && as !== 'spare' && Math.abs(p - Math.round(p)) < 0.05 ? Math.round(p).toString() : p.toFixed(1)) + '%';
  }
  if (l.unit === 'count') {
    const n = Math.round(v);
    if (as === 'scale') return String(n);
    if (n === 0) return as === 'limit' ? 'None allowed' : 'None found';
    return as === 'limit' ? `At most ${n}` : `${n} found`;
  }
  // a figure in days under one day reads in hours: "about 2 hours" (cross-check finding 9)
  if (l.unit === 'days' && as !== 'scale') { const h = hoursOf(v); if (h) return h; }
  const n = Math.abs(v - Math.round(v)) < 0.05 ? Math.round(v).toString() : v.toFixed(1);
  if (as === 'scale') return n;
  if (l.unit === 'months') return n + (n === '1' ? ' month' : ' months');
  if (l.unit === 'days') return n + (n === '1' ? ' day' : ' days');
  return l.unit ? `${n} ${l.unit}` : n;
}
/** A scale's end tick, with its unit word: "18 months". */
export const fmtEnd = (l: Pick<Line, 'unit'>, v: number) => (l.unit === 'months' || l.unit === 'days' ? fmtv(l, v) : fmtv(l, v, false, 'scale'));
/** The limit as the table prints it: "At most 40%", "At least 9 months", "None allowed". */
export const limitCell = (l: Line) => (l.unit === 'count' ? fmtv(l, l.threshold, false, 'limit') : `${l.op === 'eq' ? 'Exactly' : ceiling(l) ? 'At most' : 'At least'} ${fmtv(l, l.threshold, false, 'limit')}`);

/** How far inside (positive) or outside (negative) the limit, as a share of the scale; no reading sorts last. */
export function margin(l: Line) {
  const v = reading(l);
  if (v == null) return -1e9;
  const span = (l.gauge.max - l.gauge.min) || 1;
  return (ceiling(l) ? l.threshold - v : v - l.threshold) / span;
}
export const rank: Record<RuleState, number> = { breach: 0, tripping: 1, unchecked: 2, holds: 3 };

/** The status cell's words: "Broken, since 11:00, 3 checks in a row", "Within limit, 13.1% of the treasury to spare". */
export function status(l: Line): { cls: 'br' | 'wn' | 'ok'; icon: 'alert' | 'gap' | 'check'; word: string; small: string } {
  const s = stateOf(l), v = reading(l);
  if (s === 'breach') return { cls: 'br', icon: 'alert', word: 'Broken', small: `since ${hhmm(l.since)}, ${l.trip_count} checks in a row` };
  if (s === 'tripping') return { cls: 'wn', icon: 'alert', word: 'Outside its limit', small: `On ${l.trip_count} check${l.trip_count === 1 ? '' : 's'} so far. It counts as broken after ${l.consecutive_checks} in a row.` };
  if (s === 'unchecked' || v == null) return { cls: 'wn', icon: 'gap', word: 'Could not check', small: plain(l.reading?.reason) || 'Not checked yet' };
  const spare = ceiling(l) ? l.threshold - v : v - l.threshold;
  return { cls: 'ok', icon: 'check', word: 'Within limit', small: l.op === 'eq' || l.unit === 'count' ? '' : spareText(l, spare, v, l.threshold) };
}

/** Room left, with its base: "6.0% of the treasury to spare" for a share of the treasury, "1.8 points to spare" for any
 *  other percentage (a share of supply, a price gap), "2.4 months to spare" otherwise (review 1, row 21). Given the
 *  reading and the limit, one that prints the same as its limit reads "Right at your limit: 40.0%, and your limit is 40%". */
export function spareText(l: Pick<Line, 'unit' | 'sentence'>, spare: number, now?: number, limit?: number) {
  // a reading that prints the same as its limit is at the limit, never "0.0% ... to spare" (cross-check finding 9)
  if (now != null && limit != null && fmtv(l, now) === fmtv(l, limit)) return atLimit(fmtv(l, now), fmtv(l, limit, false, 'limit'));
  if (l.unit !== 'share') return `${fmtv(l, spare, true, 'spare')} to spare`;
  if (/of the treasury/.test(l.sentence ?? '')) return `${fmtv(l, spare, true, 'spare')} of the treasury to spare`;
  return `${(spare * 100).toFixed(1)} points to spare`;
}

/** The pill for a rule: Broken since 11:00, Could not check, Within limit. */
export function pill(l: Line): { text: string; date: string; kind: '' | 'warn' | 'ok' } {
  const s = stateOf(l);
  if (s === 'breach') return { text: 'Broken', date: l.since ? 'since ' + hhmm(l.since) : '', kind: '' };
  if (s === 'tripping') return { text: 'Outside its limit', date: `${l.trip_count} of ${l.consecutive_checks}`, kind: 'warn' };
  if (s === 'unchecked') return { text: 'Could not check', date: '', kind: 'warn' };
  return { text: 'Within limit', date: '', kind: 'ok' };
}

export const text = (l: Line, lines: Line[]) => plain(l.sentence, lines);
export const name = ruleName;
