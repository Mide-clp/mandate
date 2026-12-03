/**
 * Sorting for Sheet (S5). sortRows returns a new array; the input is not touched. Absent values (null, undefined, NaN,
 * empty text) always go last, whichever way the sort runs, so "no figure" never pretends to be the smallest or the
 * largest. Numbers compare as numbers; text compares with natural order ("Item 2" before "Item 10"); equal values keep
 * their original order.
 */
export type SortDir = 'asc' | 'desc';
export type SortState = { key: string; dir: SortDir } | null;
export type SortValue = string | number | null | undefined;

const absent = (v: SortValue) => v === null || v === undefined || (typeof v === 'number' && Number.isNaN(v)) || v === '';
const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });

export function compareValues(a: SortValue, b: SortValue): number {
  if (typeof a === 'number' && typeof b === 'number') return a - b;
  return collator.compare(String(a), String(b));
}

export function sortRows<T>(rows: readonly T[], value: (r: T) => SortValue, dir: SortDir): T[] {
  const sign = dir === 'asc' ? 1 : -1;
  return rows
    .map((r, i) => ({ r, i, v: value(r) }))
    .sort((x, y) => {
      const ax = absent(x.v), ay = absent(y.v);
      if (ax || ay) return ax === ay ? x.i - y.i : ax ? 1 : -1;
      return sign * compareValues(x.v, y.v) || x.i - y.i;
    })
    .map((e) => e.r);
}

/** The next state when a column head is pressed: a new column starts ascending (descending for figures), then flips. */
export function nextSort(current: SortState, key: string, figure = false): SortState {
  if (current?.key !== key) return { key, dir: figure ? 'desc' : 'asc' };
  return { key, dir: current.dir === 'asc' ? 'desc' : 'asc' };
}
