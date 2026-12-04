import { describe, expect, test } from 'vitest';
import { wilson, share, stateOf, pct, dayWords, Z90 } from '../../src/components/rate';

describe('rate', () => {
  test('wilson matches the hand-worked k = 0 case and is symmetric', () => {
    const [lo, hi] = wilson(0, 10);
    expect(lo).toBe(0);
    expect(hi).toBeCloseTo((Z90 * Z90) / (10 + Z90 * Z90), 6);
    const [a, b] = wilson(7, 20);
    const [c, d] = wilson(13, 20);
    expect(a).toBeCloseTo(1 - d, 9);
    expect(b).toBeCloseTo(1 - c, 9);
  });
  test('three states, as go/rate', () => {
    expect(stateOf(share(0, 0))).toBe('none');
    const few = share(6, 20);
    expect(stateOf(few)).toBe('counts');
    expect(few).toEqual({ k: 6, n: 20, min: 30, value: null, lo: null, hi: null, reason: 'too few' });
    expect(stateOf(share(12, 30))).toBe('rate');
    expect(stateOf(share(3, 5, 5))).toBe('rate');
  });
  test('pct and dates print as go/rate does', () => {
    expect([0, 1, 0.023, 0.0996, 0.48, 0.0004, 0.9996, 0.355].map(pct)).toEqual(['0%', '100%', '2.3%', '10%', '48%', 'under 0.1%', 'over 99%', '36%']);
    expect(dayWords('2026-12-04')).toBe('4 Dec 2026');
    expect(dayWords('2026-12-04T23:50:00Z')).toBe('4 Dec 2026');
  });
});
