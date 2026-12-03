// A signature: a stroke drawn from the signer's label, so each person's is always the same (prototype m.js sigPath).
export function sigPath(seed: string, w: number, hgt: number): string {
  let s = 0;
  for (const c of seed) s = (s * 31 + c.charCodeAt(0)) >>> 0;
  const r = () => (s = (s * 1664525 + 1013904223) >>> 0) / 4294967296;
  const n = 9 + Math.floor(r() * 4),
    base = hgt * 0.66;
  let x = 4;
  let d = `M${x} ${base}`;
  for (let i = 0; i < n; i++) {
    const dx = (w - 24) / n,
      up = i === 0 ? hgt * 0.62 : hgt * (0.12 + r() * 0.36),
      tall = r() > 0.72;
    const x1 = x + dx * 0.25,
      y1 = base - up * (tall ? 1.5 : 1),
      x2 = x + dx * 0.7,
      y2 = base + hgt * (0.05 + r() * 0.12),
      x3 = x + dx;
    d += ` C${x1.toFixed(1)} ${Math.max(1, y1).toFixed(1)} ${x2.toFixed(1)} ${y2.toFixed(1)} ${x3.toFixed(1)} ${(base - r() * 4).toFixed(1)}`;
    x = x3;
  }
  d += ` M${(w * 0.08).toFixed(1)} ${(base + 7).toFixed(1)} Q${(w * 0.5).toFixed(1)} ${(base + 2).toFixed(1)} ${(w - 8).toFixed(1)} ${(base + 5 + r() * 3).toFixed(1)}`;
  return d;
}
