// How a rule reads on screen: its kind (at most, at least), whether a value is outside its limit, its figures in
// the table's short form, its status, and the order the RulesTable sorts by. Built from GET /api/policy's lines.
import type { Line } from '$lib/types';
import { hhmm } from '$lib/format';
import { plain, ruleName } from '$lib/words';

export type RuleState = 'breach' | 'tripping' | 'unchecked' | 'holds';
export const stateOf = (l: Line): RuleState => (l.state === 'breached' ? 'breach' : l.state === 'tripping' ? 'tripping' : l.state === 'holding' ? 'holds' : 'unchecked');
export const ceiling = (l: Line) => l.op === 'lte' || l.op === 'lt' || l.op === 'eq';
export const bad = (l: Line, v: number) => (l.op === 'eq' ? v !== l.threshold : ceiling(l) ? (l.op === 'lt' ? v >= l.threshold : v > l.threshold) : l.op === 'gt' ? v <= l.threshold : v < l.threshold);
export const reading = (l: Line) => l.reading?.value ?? null;

/** A figure in the rule's unit, short: 52%, 11.2 mo, 3.5 days, 0. */
export function fmtv(l: Pick<Line, 'unit'>, v: number | null | undefined, long = false) {
  if (v == null) return '';
  if (l.unit === 'share') {
    const p = v * 100;
    return (Math.abs(p - Math.round(p)) < 0.05 ? Math.round(p).toString() : p.toFixed(1)) + '%';
  }
  if (l.unit === 'count') return String(Math.round(v));
  const n = Math.abs(v - Math.round(v)) < 0.05 ? Math.round(v).toString() : v.toFixed(1);
  if (l.unit === 'months') return n + (long ? (n === '1' ? ' month' : ' months') : ' mo');
  if (l.unit === 'days') return n + (n === '1' ? ' day' : ' days');
  return l.unit ? `${n} ${l.unit}` : n;
}

/** How far inside (positive) or outside (negative) the limit, as a share of the scale; no reading sorts last. */
export function margin(l: Line) {
  const v = reading(l);
  if (v == null) return -1e9;
  const span = (l.gauge.max - l.gauge.min) || 1;
  return (ceiling(l) ? l.threshold - v : v - l.threshold) / span;
}
export const rank: Record<RuleState, number> = { breach: 0, tripping: 1, unchecked: 2, holds: 3 };

/** The status cell's words: "Broken, since 11:00, 3 checks in a row", "Holds, 6% to spare". */
export function status(l: Line): { cls: 'br' | 'wn' | 'ok'; icon: 'alert' | 'gap' | 'check'; word: string; small: string } {
  const s = stateOf(l), v = reading(l);
  if (s === 'breach') return { cls: 'br', icon: 'alert', word: 'Broken', small: `since ${hhmm(l.since)}, ${l.trip_count} checks in a row` };
  if (s === 'tripping') return { cls: 'wn', icon: 'alert', word: 'Outside the limit', small: `${l.trip_count} of ${l.consecutive_checks} checks before it counts as broken` };
  if (s === 'unchecked' || v == null) return { cls: 'wn', icon: 'gap', word: 'Could not check', small: plain(l.reading?.reason) || 'No reading yet' };
  const spare = ceiling(l) ? l.threshold - v : v - l.threshold;
  return { cls: 'ok', icon: 'check', word: 'Holds', small: l.op === 'eq' ? (l.threshold === 0 ? 'none found' : 'exactly at its limit') : `${fmtv(l, spare, true)} to spare` };
}

/** The pill for a rule: Broken since 11:00, Could not check, Holds. */
export function pill(l: Line): { text: string; date: string; kind: '' | 'warn' | 'ok' } {
  const s = stateOf(l);
  if (s === 'breach') return { text: 'Broken', date: l.since ? 'since ' + hhmm(l.since) : '', kind: '' };
  if (s === 'tripping') return { text: 'Outside the limit', date: `${l.trip_count} of ${l.consecutive_checks}`, kind: 'warn' };
  if (s === 'unchecked') return { text: 'Could not check', date: '', kind: 'warn' };
  return { text: 'Holds', date: '', kind: 'ok' };
}

export const text = (l: Line, lines: Line[]) => plain(l.sentence, lines);
export const name = ruleName;
