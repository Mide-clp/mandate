import { describe, expect, it } from 'vitest';
import { sortRows, nextSort } from '../../src/table/sort';

type R = { id: string; v: number | string | null };
const ids = (rs: R[]) => rs.map((r) => r.id).join(' ');

describe('sortRows', () => {
  const rows: R[] = [{ id: 'a', v: 10 }, { id: 'b', v: null }, { id: 'c', v: 2 }, { id: 'd', v: 10 }, { id: 'e', v: NaN as unknown as number }];
  it('sorts numbers as numbers, absent values last both ways, ties stable', () => {
    expect(ids(sortRows(rows, (r) => r.v, 'asc'))).toBe('c a d b e');
    expect(ids(sortRows(rows, (r) => r.v, 'desc'))).toBe('a d c b e');
  });
  it('sorts text naturally and leaves the input alone', () => {
    const t: R[] = [{ id: '1', v: 'Item 10' }, { id: '2', v: 'item 2' }, { id: '3', v: '' }, { id: '4', v: 'Item 1' }];
    expect(ids(sortRows(t, (r) => r.v, 'asc'))).toBe('4 2 1 3');
    expect(ids(t)).toBe('1 2 3 4');
  });
});

describe('nextSort', () => {
  it('starts text ascending and figures descending, then flips', () => {
    expect(nextSort(null, 'name')).toEqual({ key: 'name', dir: 'asc' });
    expect(nextSort(null, 'amount', true)).toEqual({ key: 'amount', dir: 'desc' });
    expect(nextSort({ key: 'name', dir: 'asc' }, 'name')).toEqual({ key: 'name', dir: 'desc' });
    expect(nextSort({ key: 'name', dir: 'desc' }, 'amount', true)).toEqual({ key: 'amount', dir: 'desc' });
  });
});
