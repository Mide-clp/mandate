/**
 * The film's motion: keyframe tracks on one clock, written once and used two ways. Played, each track becomes one Web
 * Animation on the element marked data-k (translate, rotate, scale, opacity, stroke-dashoffset as individual CSS
 * properties, so an element's own resting transform is never fought over), all on one shared duration and paused,
 * seeked and played together. Still (the storyboard, reduced motion), the same tracks are sampled at a moment and
 * written as inline styles, so the still frame is exactly the film's frame. Easing is per segment, named after the
 * principles the Guide follows: slow in and slow out for anything that travels, a little overshoot (back) where a part
 * lands or springs, linear only for belts at speed.
 */
export type Val = { x?: number; y?: number; r?: number; s?: number; sx?: number; sy?: number; o?: number; dash?: number };
export type Key = { t: number; v: Val; e: string };
export type Track = { k: string; keys: Key[] };

export const E = {
  io: 'cubic-bezier(0.65, 0, 0.35, 1)',
  soft: 'cubic-bezier(0.45, 0, 0.55, 1)',
  out: 'cubic-bezier(0.22, 1, 0.36, 1)',
  in: 'cubic-bezier(0.55, 0, 1, 0.45)',
  back: 'cubic-bezier(0.34, 1.56, 0.64, 1)',
  lin: 'linear',
} as const;
export type Ease = keyof typeof E;

/** A timeline under construction: key(k, t, values, ease of the segment that starts here). */
export class Timeline {
  private map = new Map<string, Key[]>();
  constructor(readonly length: number) {}
  key(k: string, t: number, v: Val, e: Ease = 'io') {
    const list = this.map.get(k) ?? [];
    list.push({ t, v, e: E[e] });
    this.map.set(k, list);
    return this;
  }
  /** Several keys on one track: [t, values, ease?][]. */
  keys(k: string, ks: [number, Val, Ease?][]) { for (const [t, v, e] of ks) this.key(k, t, v, e ?? 'io'); return this; }
  tracks(): Track[] {
    return [...this.map].map(([k, keys]) => ({ k, keys: complete(keys.sort((a, b) => a.t - b.t), this.length) }));
  }
}

const FIELDS = ['x', 'y', 'r', 's', 'sx', 'sy', 'o', 'dash'] as const;
const DEF: Required<Val> = { x: 0, y: 0, r: 0, s: 1, sx: 1, sy: 1, o: 1, dash: 0 };

/** Every key carries every field the track uses (carried forward, the first value carried back), from 0 to the end. */
function complete(keys: Key[], length: number): Key[] {
  const used = FIELDS.filter((f) => keys.some((k) => k.v[f] !== undefined));
  const first: Val = {};
  for (const f of used) first[f] = keys.find((k) => k.v[f] !== undefined)!.v[f];
  let cur = { ...first };
  const out = keys.map((k) => { cur = { ...cur, ...k.v }; return { ...k, v: { ...cur } }; });
  if (out[0].t > 0) out.unshift({ t: 0, v: { ...out[0].v }, e: E.lin });
  if (out[out.length - 1].t < length) out.push({ t: length, v: { ...out[out.length - 1].v }, e: E.lin });
  return out;
}

const groups = (keys: Key[]) => ({
  tr: keys.some((k) => k.v.x !== undefined || k.v.y !== undefined),
  ro: keys.some((k) => k.v.r !== undefined),
  sc: keys.some((k) => k.v.s !== undefined || k.v.sx !== undefined || k.v.sy !== undefined),
  op: keys.some((k) => k.v.o !== undefined),
  da: keys.some((k) => k.v.dash !== undefined),
});

const f = (n: number) => +n.toFixed(3);
function css(v: Val, g: ReturnType<typeof groups>) {
  const o: Record<string, string | number> = {};
  if (g.tr) o.translate = `${f(v.x ?? 0)}px ${f(v.y ?? 0)}px`;
  if (g.ro) o.rotate = `${f(v.r ?? 0)}deg`;
  if (g.sc) o.scale = `${f((v.s ?? 1) * (v.sx ?? 1))} ${f((v.s ?? 1) * (v.sy ?? 1))}`;
  if (g.op) o.opacity = f(v.o ?? 1);
  if (g.da) o.strokeDashoffset = f(v.dash ?? 0);
  return o;
}

/** Web Animation keyframes for a track on a clock of the given length (seconds). */
export function keyframes(track: Track, length: number): Keyframe[] {
  const g = groups(track.keys);
  return track.keys.map((k) => ({ offset: Math.min(1, Math.max(0, k.t / length)), easing: k.e, ...css(k.v, g) }));
}

// Cubic bezier easing, for sampling a segment the way the browser would play it.
function bezier(x1: number, y1: number, x2: number, y2: number) {
  const A = (a: number, b: number) => 1 - 3 * b + 3 * a, B = (a: number, b: number) => 3 * b - 6 * a, C = (a: number) => 3 * a;
  const at = (t: number, a: number, b: number) => ((A(a, b) * t + B(a, b)) * t + C(a)) * t;
  const slope = (t: number, a: number, b: number) => 3 * A(a, b) * t * t + 2 * B(a, b) * t + C(a);
  return (x: number) => {
    if (x <= 0 || x >= 1) return x;
    let t = x;
    for (let i = 0; i < 8; i++) { const s = slope(t, x1, x2); if (Math.abs(s) < 1e-6) break; t -= (at(t, x1, x2) - x) / s; }
    let lo = 0, hi = 1;
    if (Math.abs(at(t, x1, x2) - x) > 1e-4) { t = x; for (let i = 0; i < 30; i++) { const v = at(t, x1, x2); if (v < x) lo = t; else hi = t; t = (lo + hi) / 2; } }
    return at(t, y1, y2);
  };
}
const easeFn = (e: string) => {
  const m = e.match(/cubic-bezier\(([^)]+)\)/);
  if (!m) return (x: number) => x;
  const [a, b, c, d] = m[1].split(',').map(Number);
  return bezier(a, b, c, d);
};

/** The track's values at time t (seconds), as the played animation would show them. */
export function sample(track: Track, t: number): Val {
  const ks = track.keys;
  if (t <= ks[0].t) return ks[0].v;
  for (let i = 0; i < ks.length - 1; i++) {
    const a = ks[i], b = ks[i + 1];
    if (t <= b.t) {
      const k = b.t === a.t ? 1 : easeFn(a.e)((t - a.t) / (b.t - a.t));
      const v: Val = {};
      for (const fl of FIELDS) if (a.v[fl] !== undefined) v[fl] = (a.v[fl] as number) + ((b.v[fl] as number) - (a.v[fl] as number)) * k;
      return v;
    }
  }
  return ks[ks.length - 1].v;
}

/** Writes a sampled frame onto the element as inline styles (the storyboard's stills). */
export function paint(el: SVGElement | HTMLElement, track: Track, t: number) {
  const o = css(sample(track, t), groups(track.keys));
  for (const [p, v] of Object.entries(o)) el.style.setProperty(p.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`), String(v));
}

export { DEF };
