/**
 * Procedural medallion faces for the case specimen (component-effects-studio, ported from
 * console/prototypes/studio/specimen.html). One canvas per side carries a guilloche rosette, waved rings, a raised
 * field with the coin's symbol struck deep, and an inscription ring with the name and the evidence score. The same
 * canvas feeds the colour map and the relief map. Fonts are the app's font.sans and font.mono tokens.
 * Shared by platform/ui (decision D23): the words come from the subject's inscription.
 */
/**
 * The words struck on the medal, passed in by the console (platform/ui, decision D23): the front ring, and the back's
 * title, line and ring. Anything left out gets a plain platform default; the research console passes RESEARCH_WORDS.
 */
export type Inscription = { front?: string; backTitle?: string; backLine?: string; backRing?: string; scoreWord?: string };

/** score: a number out of 100, a printed figure ("72.5"), or null for no score; stage (optional) joins the inscription. */
export type FaceSubject = { name: string; symbol: string; score: number | string | null; stage?: string; inscription?: Inscription };

/** The research console's own words, for its pass-through (they were the only words before the move). */
export const RESEARCH_WORDS = (s: FaceSubject): Inscription => {
  const figure = s.score === null ? null : typeof s.score === 'number' ? String(Math.round(s.score)) : s.score;
  const score = figure === null ? (s.inscription?.scoreWord ?? 'no score') : `${figure} / 100`;
  const words = s.inscription ?? {};
  return {
    front: s.stage ? `${s.name.toUpperCase()} · EVIDENCE ${figure ?? 'NO SCORE'} OF 100 · ${s.stage.toUpperCase()} · ` : `${s.name.toUpperCase()} · EVIDENCE ${score.toUpperCase()} · RESEARCHED BY THE HARNESS · `,
    backTitle: 'Harness', backLine: 'PAPER BOOK · EST 2026', backRing: 'RESEARCHED BY THE HARNESS · FOR PAPER TRADING ONLY · ',
  };
};

/** A short symbol from a name: "$WIF" gives WIF, "Jupiter" JUP, "Loopscale Curation" LC. */
export function symbolOf(name: string): string {
  const clean = name.replace(/[^\p{L}\p{N}\s]/gu, ' ').trim();
  const words = clean.split(/\s+/).filter(Boolean);
  if (!words.length) return '?';
  if (/^\$/.test(name.trim()) || words.length === 1) return words[0].slice(0, 4).toUpperCase();
  return words.slice(0, 3).map((w) => w[0]).join('').toUpperCase();
}

/** A stable hue 0 to 360 from the name, so each coin has its own metal tint. */
export function hueOf(name: string): number {
  let h = 2166136261;
  for (let i = 0; i < name.length; i++) { h ^= name.charCodeAt(i); h = Math.imul(h, 16777619); }
  return (h >>> 0) % 360;
}

/** The app's sans and mono stacks from the tokens (font.sans, font.mono), so a brand's faces strike the medal too. */
const face = (name: '--font-sans' | '--font-mono'): string => {
  const fallback = name === '--font-sans' ? 'Inter, system-ui, sans-serif' : '"JetBrains Mono", ui-monospace, monospace';
  if (typeof document === 'undefined') return fallback;
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback;
};

export async function loadFaceFonts(): Promise<void> {
  if (typeof document === 'undefined' || !document.fonts) return;
  await Promise.all([document.fonts.load(`500 64px ${face('--font-sans')}`), document.fonts.load(`500 32px ${face('--font-mono')}`)]).catch(() => undefined);
}

export function paintFace(s: FaceSubject, side: 'front' | 'back', size = 512): HTMLCanvasElement {
  const sans = face('--font-sans'), mono = face('--font-mono');
  const c = document.createElement('canvas');
  c.width = c.height = size;
  const g = c.getContext('2d');
  if (!g) return c;
  const m = size / 2;
  const grad = g.createRadialGradient(m * 0.8, m * 0.7, 10, m, m, m);
  grad.addColorStop(0, '#e6e6e6'); grad.addColorStop(1, '#c2c2c2');
  g.fillStyle = grad; g.fillRect(0, 0, size, size);
  g.save(); g.translate(m, m);
  // Guilloche rosette: overlapping offset circles, the engraver's lathe pattern.
  g.strokeStyle = 'rgba(60,60,60,.42)'; g.lineWidth = Math.max(1, size / 1024);
  const petals = side === 'front' ? 48 : 36, rr = m * 0.36;
  for (let i = 0; i < petals; i++) { const a = (i / petals) * Math.PI * 2; g.beginPath(); g.arc(Math.cos(a) * rr * 0.52, Math.sin(a) * rr * 0.52, rr, 0, Math.PI * 2); g.stroke(); }
  // Fine concentric rings with a wave, outside the rosette.
  for (let k = 0; k < 22; k++) {
    const r0 = m * (0.62 + k * 0.0125);
    g.beginPath();
    for (let t = 0; t <= 240; t++) { const a = (t / 240) * Math.PI * 2; const r = r0 + Math.sin(a * 24 + k * 0.5) * m * 0.004; if (t) g.lineTo(Math.cos(a) * r, Math.sin(a) * r); else g.moveTo(Math.cos(a) * r, Math.sin(a) * r); }
    g.closePath(); g.strokeStyle = `rgba(50,50,50,${0.18 + (k % 3 === 0 ? 0.2 : 0)})`; g.stroke();
  }
  // Raised inner field for the symbol.
  g.beginPath(); g.arc(0, 0, m * 0.5, 0, Math.PI * 2);
  const fg = g.createRadialGradient(-m * 0.1, -m * 0.15, 4, 0, 0, m * 0.5); fg.addColorStop(0, '#f0f0f0'); fg.addColorStop(1, '#cfcfcf');
  g.fillStyle = fg; g.fill();
  g.lineWidth = size / 340; g.strokeStyle = 'rgba(40,40,40,.65)'; g.stroke();
  g.beginPath(); g.arc(0, 0, m * 0.46, 0, Math.PI * 2); g.lineWidth = Math.max(1, size / 900); g.stroke();
  g.fillStyle = '#4a4a4a'; g.textAlign = 'center'; g.textBaseline = 'middle';
  const figure = s.score === null ? null : typeof s.score === 'number' ? String(Math.round(s.score)) : s.score;
  const score = figure === null ? (s.inscription?.scoreWord ?? 'no score') : `${figure} / 100`;
  const words = s.inscription ?? {};
  if (side === 'front') {
    const fs = s.symbol.length > 4 ? m * 0.24 : s.symbol.length > 3 ? m * 0.3 : m * 0.4;
    g.font = `500 ${fs}px ${sans}`;
    g.shadowColor = 'rgba(255,255,255,.7)'; g.shadowOffsetX = -size / 400; g.shadowOffsetY = -size / 400;
    g.fillText(s.symbol, 0, m * 0.02); g.shadowColor = 'transparent';
    g.font = `400 ${m * 0.06}px ${mono}`; g.fillStyle = '#555'; g.fillText(score, 0, m * 0.3);
  } else {
    g.font = `500 ${m * 0.15}px ${sans}`; g.fillText(words.backTitle ?? 'Platform', 0, -m * 0.04);
    g.font = `400 ${m * 0.05}px ${mono}`; g.fillText(words.backLine ?? 'PAPER · EST 2026', 0, m * 0.12);
  }
  // Inscription ring, letter by letter.
  const front = words.front ?? (s.stage ? `${s.name.toUpperCase()} · ${score.toUpperCase()} · ${s.stage.toUpperCase()} · ` : `${s.name.toUpperCase()} · ${score.toUpperCase()} · `);
  const text = side === 'front' ? front : (words.backRing ?? 'STRUCK ON THE PLATFORM · FOR PAPER TRADING ONLY · ');
  g.font = `500 ${m * 0.058}px ${mono}`; g.fillStyle = '#3e3e3e';
  const R = m * 0.9, step = (Math.PI * 2) / text.length;
  for (let i = 0; i < text.length; i++) { g.save(); g.rotate(i * step - Math.PI / 2); g.translate(0, -R); g.fillText(text[i], 0, 0); g.restore(); }
  g.beginPath(); g.arc(0, 0, m * 0.955, 0, Math.PI * 2); g.lineWidth = size / 200; g.strokeStyle = 'rgba(40,40,40,.5)'; g.stroke();
  g.restore();
  return c;
}

/** The flat medallion for the no-WebGL fallback and the stage tabs: the front face, clipped round, tinted by a hue. */
export function thumbnail(s: FaceSubject, hue: number, size = 256): string {
  const face = paintFace(s, 'front', size * 2);
  const t = document.createElement('canvas'); t.width = t.height = size;
  const g = t.getContext('2d');
  if (!g) return '';
  g.beginPath(); g.arc(size / 2, size / 2, size / 2 - 1, 0, Math.PI * 2); g.clip(); g.drawImage(face, 0, 0, size, size);
  g.globalCompositeOperation = 'multiply'; g.fillStyle = `hsl(${hue} 16% 64%)`; g.fillRect(0, 0, size, size);
  return t.toDataURL();
}

/**
 * Whether a WebGL context can be made at all (checked before three is fetched), and whether it is a software
 * rasteriser (SwiftShader, llvmpipe), which gets the light rig: standard materials, no antialias, pixel ratio 1, 30 fps.
 */
export function webglProbe(): { ok: boolean; soft: boolean } {
  if (typeof document === 'undefined') return { ok: false, soft: false };
  try {
    const c = document.createElement('canvas');
    const gl = (c.getContext('webgl2') ?? c.getContext('webgl')) as WebGLRenderingContext | null;
    if (!gl) return { ok: false, soft: false };
    const info = gl.getExtension('WEBGL_debug_renderer_info');
    const name = String(info ? gl.getParameter(info.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER));
    gl.getExtension('WEBGL_lose_context')?.loseContext();
    return { ok: true, soft: /swiftshader|llvmpipe|software|basic render/i.test(name) };
  } catch { return { ok: false, soft: false }; }
}

/** A CSS colour token resolved to an rgb triplet 0 to 1 (tokens are oklch, which three cannot parse). */
export function tokenRgb(name: string, el: Element = document.documentElement): [number, number, number] {
  const v = getComputedStyle(el).getPropertyValue(name).trim() || '#000';
  const c = document.createElement('canvas'); c.width = c.height = 1;
  const g = c.getContext('2d', { willReadFrequently: true });
  if (!g) return [0, 0, 0];
  g.fillStyle = '#000'; g.fillStyle = v; g.fillRect(0, 0, 1, 1);
  const d = g.getImageData(0, 0, 1, 1).data;
  return [d[0] / 255, d[1] / 255, d[2] / 255];
}
