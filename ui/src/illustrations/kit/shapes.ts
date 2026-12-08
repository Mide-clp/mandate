/**
 * Small geometry helpers for the kit drawings: polygon offset (for the border band of a platform), convex hull (for a
 * cast shadow), a five-point star (the coin emblem), a sparkle and a speech bubble. They are pure functions of numbers.
 */
type V = [number, number];

const area = (p: V[]) => p.reduce((s, [x, y], i) => { const [x2, y2] = p[(i + 1) % p.length]; return s + x * y2 - x2 * y; }, 0) / 2;

/** Insets a simple polygon by d (a negative d makes it larger), with mitred corners. */
export function inset(p: V[], d: number): V[] {
  const s = area(p) > 0 ? 1 : -1;
  const n = p.length;
  const lines = p.map((a, i) => {
    const b = p[(i + 1) % n];
    const ex = b[0] - a[0], ey = b[1] - a[1], l = Math.hypot(ex, ey) || 1;
    const nx = (-ey / l) * s, ny = (ex / l) * s; // Inward normal.
    return { a: [a[0] + nx * d, a[1] + ny * d] as V, e: [ex, ey] as V };
  });
  return p.map((_, i) => {
    const L1 = lines[(i - 1 + n) % n], L2 = lines[i];
    const den = L1.e[0] * L2.e[1] - L1.e[1] * L2.e[0];
    if (Math.abs(den) < 1e-9) return L2.a;
    const t = ((L2.a[0] - L1.a[0]) * L2.e[1] - (L2.a[1] - L1.a[1]) * L2.e[0]) / den;
    return [L1.a[0] + L1.e[0] * t, L1.a[1] + L1.e[1] * t] as V;
  });
}

/** Convex hull (monotone chain). */
export function hull(ps: V[]): V[] {
  const p = [...ps].sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const cross = (o: V, a: V, b: V) => (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0]);
  const lo: V[] = [], hi: V[] = [];
  for (const q of p) { while (lo.length >= 2 && cross(lo[lo.length - 2], lo[lo.length - 1], q) <= 0) lo.pop(); lo.push(q); }
  for (const q of [...p].reverse()) { while (hi.length >= 2 && cross(hi[hi.length - 2], hi[hi.length - 1], q) <= 0) hi.pop(); hi.push(q); }
  return [...lo.slice(0, -1), ...hi.slice(0, -1)];
}

const f = (n: number) => +n.toFixed(2);

/** A five-point star, centred at 0,0, with outer radius r, with a point up. */
export const star = (r: number, k = 0.45) =>
  'M' + Array.from({ length: 10 }, (_, i) => { const a = -Math.PI / 2 + (i * Math.PI) / 5; const rr = i % 2 ? r * k : r; return `${f(Math.cos(a) * rr)} ${f(Math.sin(a) * rr)}`; }).join(' L') + 'Z';

/** A four-point sparkle, radius r. */
export const sparkle = (r: number) => {
  const q = r * 0.16;
  return `M0 ${-r} C${q} ${-q} ${q} ${-q} ${r} 0 C${q} ${q} ${q} ${q} 0 ${r} C${-q} ${q} ${-q} ${q} ${-r} 0 C${-q} ${-q} ${-q} ${-q} 0 ${-r}Z`;
};

/** A rounded speech bubble, w x h, centred on 0,0, with a tail at the bottom (tail -1 left, 1 right). */
export const bubble = (w: number, h: number, tail = -1, r = 7) => {
  const x = -w / 2, y = -h / 2, tx = tail < 0 ? x + w * 0.28 : x + w * 0.72;
  return `M${x + r} ${y} H${x + w - r} Q${x + w} ${y} ${x + w} ${y + r} V${y + h - r} Q${x + w} ${y + h} ${x + w - r} ${y + h} H${tx + 6} L${tx + tail * 2} ${y + h + 8} L${tx - 4} ${y + h} H${x + r} Q${x} ${y + h} ${x} ${y + h - r} V${y + r} Q${x} ${y} ${x + r} ${y}Z`;
};
