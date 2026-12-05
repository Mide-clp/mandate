/** Time domain for a Lanes stage: the data's extent padded 4 percent, or the last 24 h or 7 d to now. */
export type Range = 'all' | '7d' | '24h';
export const RANGE_NEXT: Record<Range, Range> = { all: '7d', '7d': '24h', '24h': 'all' };
export const RANGE_WORD: Record<Range, string> = { all: 'everything', '7d': 'the last 7 days', '24h': 'the last 24 hours' };
export function domainOf(spans: { start: number; end: number }[], range: Range, now = Date.now()): [number, number] {
  if (range === '24h') return [now - 86400e3, now];
  if (range === '7d') return [now - 7 * 86400e3, now];
  if (!spans.length) return [now - 86400e3, now];
  const a = Math.min(...spans.map((s) => s.start)), b = Math.max(...spans.map((s) => s.end));
  const pad = Math.max(60e3, (b - a) * 0.04);
  return [a - pad, b + pad];
}
