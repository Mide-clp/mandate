/** The declaration shape, one file per table in #lib/table/declarations (tables skill). */
export type Kind =
  | 'select' | 'text' | 'lozenge' | 'num' | 'delta' | 'usd' | 'time' | 'ago' | 'date' | 'hash' | 'expand' | 'actions'
  /** The row's name: ink 500 over an optional muted second line (`sub`); the first data column of a research list. */
  | 'name'
  /** An evidence score out of 100: mono figure with a 48 x 2 score rule beside it. */
  | 'score'
  /** A 0 to 1 probability printed "about N in 10" (component-plain-language rule 4); `7 in 10` in the cell. */
  | 'chance'
  /** A signed percentage, one decimal, right-aligned mono (`+41.1%`). */
  | 'pct'
  /** A large dollar figure in compact form (`$51.6M`), for market sizes; costs keep `usd` and formatUsd. */
  | 'big-usd';

/** Why a value can be absent (component-table-cell ladder). `na` and `notYet` explain once, in the header tip or the group line. */
export type Absent = { na?: string; notYet?: string; missing?: string };

export type Col<T> = {
  id: string; label: string; kind: Kind; width: number | 'fill'; min?: number;
  sortable?: boolean;
  /** One sentence shown on header hover and focus: what the column counts, and when a value is absent. */
  definition?: string; hand?: boolean;
  /** Width in the hand frame when it differs from the desk width; hand columns sum to 358 at 390 wide. */
  handWidth?: number | 'fill';
  accessor: (r: T) => unknown;
  /** `name` kind: the muted line under the name. */
  sub?: (r: T) => string | null | undefined;
  /** Status word override for `lozenge` cells (`Failed checks` on a dropped candidate). */
  word?: (r: T) => string | undefined;
  /** Link target for `name` cells (a real anchor, so middle click opens a tab). */
  href?: (r: T) => string | undefined;
  absent?: Absent;
  /** Keep the column even when every row lacks a value (default: such a column is dropped, table-cell rule). */
  keep?: boolean;
  /** Phone card slot: `title` (the name), `figure` (top right), `meta` (the mono line under the name). Default meta for hand columns. */
  card?: 'title' | 'figure' | 'meta' | 'status';
  /** false: phone cards only (a stage column inside a table grouped by stage says nothing new). */
  desk?: boolean;
};

export type RowAction<T = never> = { label: string; action: string; destructive?: boolean; primary?: boolean; when?: (r: T) => boolean };
export type Group<T> = {
  by: keyof T | ((r: T) => string);
  /** Fixed order; keys not listed follow in order of first appearance, then `last` (unknowns sort last). */
  order?: string[]; last?: string[];
  collapsed: string[];
  /** Collapse every group past the first n (lists grouped by a free key, such as claims by asset). */
  collapseAfter?: number;
  summary: 'median' | 'none'; summarise?: string[];
  labels?: Record<string, string>;
  /** Group keys are names (assets), printed as written rather than as uppercase micro-labels. */
  names?: boolean;
  /** One line per group, printed in its header: names what that group's rows lack, once (table-cell rule). */
  notes?: Record<string, string> | ((key: string, rows: T[]) => string | undefined);
};
export type Decl<T> = {
  id: string; rowHeight: 'data' | 'action' | 'double'; columns: Col<T>[]; rowKey: (r: T) => string; rowLabel?: (r: T) => string;
  sort?: { id: string; desc: boolean };
  group?: Group<T>;
  select?: { batch: { label: string; action: string; destructive?: boolean }[] };
  expand?: 'inline' | 'inspector' | 'both' | 'navigate';
  /** Two visible row actions at most; everything else in the overflow menu, destructive last. */
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  actions?: { visible: RowAction<any>[]; overflow?: RowAction<any>[] };
  presets?: { label: string; filter: Record<string, unknown>; test?: (r: T) => boolean }[];
  /** The filter bar's search: the noun for counts and the empty line, and the text a row matches on. */
  search?: { noun: string; placeholder: string; text: (r: T) => string };
  unitLine?: string; virtual?: boolean;
};

const NUMERIC: Kind[] = ['num', 'delta', 'usd', 'score', 'chance', 'pct', 'big-usd'];
export const isNumeric = (k: Kind) => NUMERIC.includes(k);
export const isData = (k: Kind) => k !== 'select' && k !== 'actions' && k !== 'expand';
export const absentValue = (v: unknown) => v === null || v === undefined || v === '' || (typeof v === 'number' && !Number.isFinite(v));

/** Median of numeric values; n/a where fewer than two rows have a value (tables skill). */
export function median(values: unknown[], kind: Kind): string {
  const nums = values.map((v) => (typeof v === 'string' ? Number(v) : v)).filter((v): v is number => typeof v === 'number' && Number.isFinite(v)).sort((a, b) => a - b);
  if (nums.length < 2) return 'n/a';
  const m = nums.length % 2 ? nums[(nums.length - 1) / 2] : (nums[nums.length / 2 - 1] + nums[nums.length / 2]) / 2;
  if (kind === 'usd') return formatUsd(m);
  if (kind === 'big-usd') return compactUsd(m);
  if (kind === 'chance') return chanceCell(m);
  if (kind === 'pct') return pct(m);
  const s = Number.isInteger(m) ? String(m) : m.toFixed(1);
  return kind === 'delta' && m > 0 ? `+${s}` : s;
}

/** Confidence (the desk's words, 18 Oct 2026): low under 45%, medium 45 to 69%, high 70% and up, with the percent. */
const confWord = (p: number) => (p < 0.45 ? 'low' : p < 0.7 ? 'medium' : 'high');
const confPct = (p: number) => `${Math.round(Math.max(0, Math.min(1, p)) * 100)}%`;
/** Cell form: "Low 30%". */
export function chanceCell(p: number): string {
  const w = confWord(p);
  return `${w[0].toUpperCase()}${w.slice(1)} ${confPct(p)}`;
}
/** Sentence form: "low (30%)", read after the word confidence. */
export function chanceWords(p: number): string {
  return `${confWord(p)} (${confPct(p)})`;
}
export const pct = (n: number) => `${n > 0 ? '+' : ''}${n.toFixed(1)}%`;
/** Compact dollars for market sizes: $940, $51.6M, $1.2B. */
export function compactUsd(v: number | string): string {
  const n = Number(v);
  if (!Number.isFinite(n)) return 'n/a';
  const a = Math.abs(n), s = n < 0 ? '-' : '';
  if (a >= 1e9) return `${s}$${(a / 1e9).toFixed(1)}B`;
  if (a >= 1e6) return `${s}$${(a / 1e6).toFixed(1)}M`;
  if (a >= 1e3) return `${s}$${(a / 1e3).toFixed(1)}k`;
  return `${s}$${a.toFixed(0)}`;
}

/** Money rule: the one formatUsd in #lib/money (cost ledger skill), re-exported for the table cells. */
import { formatUsd } from '#lib/money';
export { formatUsd };
