// S14 How it works, the slim Guide: the isometric drawing, ported from the prototype's guide.js (docs/design/
// prototype; the engine re-modelled from design/retired/guide-drawing). Plain code that returns one inline SVG as a
// string: the model (boxes, cylinders, spheres and flat faces), three views, the paths with their travelling
// capsules, labels placed clear of each other (numbers on a phone), and the state each tab draws. The words and
// live numbers are passed in (guide.ts builds them from GET /api/guide and /api/mode); nothing here is typed data.

export type Kind = 'bring' | 'approve' | 'source' | 'store' | 'work' | 'get';
export type Part = {
  id: string;
  no: number;
  name: string;
  kind: Kind;
  layer: 'out' | 'sto' | 'job' | 'own';
  means: string;
  /** where you meet it: the place's name, the one thing you do there (the label in How to use it), and its link */
  place: string;
  act: string;
  href: string;
  live: string;
};
export type Step = { name: string; parts: string[]; line: string };
export type Stop = { name: string; p: string; pipes: string[]; route?: string; broke?: boolean; cap: [string, Cap]; line: string };
export type Cap = 'n' | 'g' | 'r' | 'p';
export type Layers = { part: boolean; pipe: boolean; cap: boolean; lab: boolean };
export type ViewId = 'iso' | 'top' | 'front';
export type Tab = 'build' | 'life' | 'use' | 'whole';
export type St = {
  tab: Tab;
  step: number;
  station: number;
  view: ViewId;
  zoom: number;
  cx: number | null;
  cy: number | null;
  exploded: boolean;
  sel: string | null;
  layers: Layers;
  anim: number | null;
};
/** What the drawing prints on the parts' faces. */
export type Faces = { sign: string | null; mark: string; dial: string };
export type Words = { parts: Part[]; build: Step[]; stops: Stop[]; faces: Faces; pipeCaps: Record<string, string> };

export const KIND: Record<Kind, string> = { bring: 'Yours', approve: 'Needs your signature', source: 'Outside source', store: 'Where records are kept', work: 'Mandate working', get: 'What you get' };

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

/* ---------- the model: X runs down to the right, Z down to the left, Y up ---------- */
type V3 = [number, number, number];
type Prim =
  | { t: 'box'; part: string; mat: string; b: [number, number, number, number, number, number] }
  | { t: 'cyl'; part: string; mat: string; c: [number, number]; r: number; a0: number; a1: number }
  | { t: 'sph'; part: string; mat: string; p: V3; r: number };
type Extra = { part: string; o3: V3; u3: V3; v3: V3; svg: string; spin?: [number, number] };

function model(f: Faces) {
  const PR: Prim[] = [], EX: Extra[] = [];
  const box = (part: string, mat: string, x0: number, x1: number, y0: number, y1: number, z0: number, z1: number) => PR.push({ t: 'box', part, mat, b: [x0, x1, y0, y1, z0, z1] });
  const cyl = (part: string, mat: string, cx: number, cz: number, r: number, y0: number, y1: number) => PR.push({ t: 'cyl', part, mat, c: [cx, cz], r, a0: y0, a1: y1 });
  const sph = (part: string, mat: string, x: number, y: number, z: number, r: number) => PR.push({ t: 'sph', part, mat, p: [x, y, z], r });
  const face = (part: string, o3: V3, u3: V3, v3: V3, svg: string, spin?: [number, number]) => EX.push({ part, o3, u3, v3, svg, spin });

  // Mandate's base, inside its own line
  box('plate', 'plate', 16, 204, -8, 0, 16, 204);
  // Solana: linked blocks outside Mandate's line; your Squads and your signers sit on it
  for (let i = 0; i < 4; i++) {
    box('solana', i === 3 ? 'out3' : 'out', 16 + i * 48, 56 + i * 48, 0, 14, 232, 304);
    if (i) box('solana', 'out2', 6 + i * 48, 16 + i * 48, 5, 9, 262, 274);
  }
  face('solana', [16, 13, 304], [1, 0, 0], [0, -1, 0], `<text x="20" y="9.5" class="zl" text-anchor="middle" style="font-size:8px">Solana</text>`);
  // your Squads: pen-tinted like everything that is yours, its mark on its face, the signing locks on its side,
  // and the tokens on top as flat bars stacked by token
  box('squads', 'tre', 22, 110, 14, 50, 238, 296);
  face('squads', [110, 48, 296], [0, 0, -1], [0, -1, 0], `${f.sign ? `<text x="29" y="14" class="zl" text-anchor="middle" style="font-size:9px">${esc(f.sign)}</text>` : ''}${[0, 1, 2].map((i) => `<circle cx="${17 + i * 12}" cy="25" r="4" class="lock"/>`).join('')}`);
  face('squads', [22, 48, 296], [1, 0, 0], [0, -1, 0], `<rect x="5" y="4" width="78" height="26" rx="5" class="mark"/><text x="44" y="23.5" class="markt" text-anchor="middle" style="font-size:17px">${esc(f.mark)}</text>`);
  const bars = (x0: number, z0: number, n: number, mat: string) => {
    for (let i = 0; i < n; i++) box('squads', i % 2 ? mat + '2' : mat, x0, x0 + 26, 50 + i * 5, 50 + i * 5 + 4.2, z0, z0 + 14);
  };
  bars(30, 246, 6, 'hotb'); bars(66, 246, 4, 'bar'); bars(30, 272, 2, 'bar'); bars(66, 272, 1, 'bar');
  // your signers: three seals in pen blue
  const seal = (x: number, z: number) => { cyl('signers', 'pen', x, z, 7, 14, 18); cyl('signers', 'pen', x, z, 2.6, 18, 30); sph('signers', 'pen', x, 34, z, 5); };
  seal(140, 268); seal(162, 268); seal(184, 268);
  // CoinGecko: its own named block beyond the line, a price trace on its face
  box('cg', 'out', 36, 120, 0, 34, -78, -20);
  face('cg', [36, 32, -20], [1, 0, 0], [0, -1, 0], `<text x="42" y="12" class="zl" text-anchor="middle" style="font-size:10px">CoinGecko</text><path d="M16 26L26 23L34 25L44 19L54 21L68 15" class="trace"/>`);
  // the Record: a stack, one layer per day of notes
  for (let i = 0; i < 6; i++) cyl('record', i % 2 ? 'rec2' : 'rec', 176, 48, 16, i * 8, i * 8 + 6.5);
  // Mandate working: a machine with an intake on top, a dial on its face and a turning cycle arrow
  const machine = (id: string, x0: number, x1: number, z0: number, z1: number, h: number, glyph: (cx: number, cy: number, r: number) => string) => {
    box(id, 'own', x0, x1, 0, h, z0, z1); box(id, 'own2', x0 + 10, x1 - 10, h, h + 5, z0 + 10, z0 + 22);
    const w = x1 - x0, cx = w / 2, cy = h / 2, r = Math.min(w, h) * 0.32;
    face(id, [x0, h, z1], [1, 0, 0], [0, -1, 0], `<circle cx="${cx}" cy="${cy}" r="${r}" class="dial"/>${glyph(cx, cy, r)}<g class="cyc"><path d="M${cx + r + 3} ${cy}A${r + 3} ${r + 3} 0 1 1 ${cx} ${cy - r - 3}" class="cycp"/><path d="M${cx - 2} ${cy - r - 6}L${cx + 1} ${cy - r - 3}L${cx - 2} ${cy - r}" class="cycp"/>%SPIN%</g>`, [cx, cy]);
  };
  machine('read', 30, 80, 30, 74, 40, (cx, cy, r) => `<circle cx="${cx - r * 0.15}" cy="${cy - r * 0.15}" r="${r * 0.42}" class="glass"/><path d="M${cx + r * 0.16} ${cy + r * 0.16}L${cx + r * 0.55} ${cy + r * 0.55}" class="glass"/>`);
  // the dial reads the check's cadence ("1 day": a note's conditions are checked once a day)
  machine('check', 110, 160, 118, 162, 40, (cx, cy, r) => {
    const sz = f.dial.length > 2 ? r * 0.62 : r;
    return `<text x="${cx}" y="${cy + sz * 0.36}" class="dialt" text-anchor="middle" style="font-size:${sz.toFixed(2)}px">${esc(f.dial)}</text>`;
  });
  // the note: a standing sheet with its conditions, each with its mark; the second breaks in the story
  box('note', 'doc', 92, 142, 0, 56, 46, 49);
  const crow = (i: number, y: number) => `<g class="${i === 1 ? '%C2%' : 'cok'}"><circle cx="8" cy="${y}" r="2.8" class="cdot"/><rect x="14" y="${y - 1.4}" width="${[30, 26, 32, 22][i]}" height="2.8" rx="1" class="docln cl"/></g>`;
  face('note', [92, 54, 49], [1, 0, 0], [0, -1, 0], `<rect x="4" y="4" width="42" height="6" rx="1.5" class="docbar"/><rect x="4" y="14" width="34" height="2.4" rx="1" class="docln"/>${[0, 1, 2, 3].map((i) => crow(i, 24 + i * 7)).join('')}<path d="M4 50h42" class="docln2"/>`);
  // the fix to sign: a sheet standing at the check's output, with a signature line
  box('fix', 'doc', 184, 187, 0, 46, 116, 150);
  face('fix', [187, 44, 116], [0, 0, 1], [0, -1, 0], `<rect x="3" y="3" width="28" height="6" rx="1.5" class="docbar"/><rect x="3" y="13" width="22" height="2.4" rx="1" class="docln"/><rect x="3" y="18" width="26" height="2.4" rx="1" class="docln"/><rect x="3" y="23" width="18" height="2.4" rx="1" class="docln"/><path d="M4 36Q9 30 13 35T22 33" class="docsig"/><path d="M3 40H29" class="docln2"/>`);
  return { PR, EX };
}

/* ---------- paths: the way things travel, with the item each carries ---------- */
type Pipe = { id: string; from: string; to: string; cap: string; c: Cap; y?: number; pts: [number, number][] };
const PIPES0: Pipe[] = [
  { id: 'sq-read', from: 'squads', to: 'read', cap: '', c: 'p', pts: [[45, 238], [45, 74]] },
  { id: 'cg-read', from: 'cg', to: 'read', cap: '', c: 'n', pts: [[56, -20], [56, 30]] },
  { id: 'read-note', from: 'read', to: 'note', cap: '', c: 'g', pts: [[80, 47], [92, 47]] },
  { id: 'note-rec', from: 'note', to: 'record', cap: '', c: 'g', pts: [[142, 47], [160, 47]] },
  { id: 'note-check', from: 'note', to: 'check', cap: '', c: 'g', pts: [[135, 49], [135, 118]] },
  { id: 'read-check', from: 'read', to: 'check', cap: '', c: 'n', pts: [[72, 74], [72, 140], [110, 140]] },
  { id: 'check-fix', from: 'check', to: 'fix', cap: '', c: 'r', pts: [[160, 134], [184, 134]] },
  { id: 'fix-sq', from: 'fix', to: 'squads', cap: '', c: 'g', pts: [[194, 150], [194, 220], [60, 220], [60, 238]] },
  { id: 'sig-sq', from: 'signers', to: 'squads', cap: '', c: 'p', y: 15, pts: [[132, 268], [110, 268]] }
];
// where each label points, and the side it prefers
const ANCHOR: Record<string, [V3, 'u' | 'd' | 'l' | 'r']> = {
  solana: [[16, 6, 280], 'l'], squads: [[43, 80, 253], 'u'], signers: [[162, 0, 304], 'd'], cg: [[78, 34, -49], 'u'], read: [[55, 45, 52], 'u'],
  note: [[117, 56, 47], 'u'], record: [[176, 48, 48], 'r'], check: [[135, 0, 162], 'd'], fix: [[187, 46, 133], 'r']
};
const LORDER = ['cg', 'record', 'note', 'read', 'squads', 'check', 'fix', 'solana', 'signers'];

/* ---------- projection: three views ---------- */
const C30 = Math.cos(Math.PI / 6);
export const VIEWS: Record<ViewId, { name: string; raw: (p: V3) => [number, number]; V: V3 }> = {
  iso: { name: '3D', raw: (p) => [(p[0] - p[2]) * C30, (p[0] + p[2]) * 0.5 - p[1]], V: [-1, -1, -1] },
  top: { name: 'Top', raw: (p) => [(p[0] - p[2]) * C30, (p[0] + p[2]) * 0.5], V: [0, -1, 0] },
  front: { name: 'Front', raw: (p) => [(p[0] - p[2]) * C30, (p[0] + p[2]) * 0.16 - p[1]], V: [-1, -0.3, -1] }
};
const dot = (a: V3, b: V3) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
/* taken apart: each of Mandate's parts lifts by kind and slides sideways along the drawing's axes, so no part covers another */
const LIFT = { out: 0, sto: 34, job: 68, own: 102 };
const SIDE: Record<string, V3> = { cg: [-10, 0, -80], read: [-60, 0, 20], note: [-10, 0, 40], record: [60, 0, -40], check: [-14, 0, 50], fix: [100, 0, 0] };

type Pt = [number, number];
type Fit = { s: number; ox: number; oy: number };
type K = {
  phone: boolean;
  vb: number[];
  reduced: boolean;
  st: St;
  sel: string | null;
  labels: boolean;
  zoom: number;
  build?: number | null;
  anim?: number | null;
  activePipes?: string[];
  freshPipes?: string[];
  moving?: string[];
  hot?: string[];
  broke?: boolean;
  use?: boolean;
  exploded?: boolean;
  noteBox?: number[] | null;
};

export const SW = 620, SH = 420;
const BOUND: V3[] = [[6, 0, 214], [6, 0, 6], [214, 0, 6], [214, 0, 214], [6, 0, 214]];
const TONES: Record<string, [string, string, string]> = {
  plate: ['m-plate-t', 'm-plate-s', 'm-plate-f'], own: ['m-own-t', 'm-own-s', 'm-own-f'], own2: ['m-own-s', 'm-own-f', 'm-own-f'],
  out: ['m-out-t', 'm-out-s', 'm-out-f'], out2: ['m-out-s', 'm-out-f', 'm-out-f'], out3: ['m-out-s', 'm-out-f', 'm-out-f'],
  rec: ['m-rec-t', 'm-rec-s', 'm-rec-f'], rec2: ['m-rec2-t', 'm-rec2-s', 'm-rec2-f'],
  bar: ['m-coin-t', 'm-coin-s', 'm-coin-f'], bar2: ['m-coin2-t', 'm-coin-s', 'm-coin-f'], hotb: ['m-hot-0', 'm-hot-1', 'm-hot-2'], hotb2: ['m-hot-0', 'm-hot-2', 'm-hot-2'], tre: ['m-tre-t', 'm-tre-s', 'm-tre-f'],
  pen: ['m-pen-t', 'm-pen-s', 'm-pen-f'], doc: ['m-doc', 'm-doc', 'm-doc-s']
};
const tintable = ['tre', 'own', 'own2', 'out', 'out2', 'out3', 'rec', 'rec2', 'doc'];
const toneOf = (n: V3) => (n[1] > 0.5 ? 0 : n[0] > 0.5 ? 1 : 2);
const capCls: Record<Cap, string> = { n: 'cap-n', g: 'cap-g', r: 'cap-r', p: 'cap-p' };

let ctx: CanvasRenderingContext2D | null = null;
let family = '';
function tw(t: string, font = '600 12px') {
  if (typeof document === 'undefined') return t.length * 7;
  if (!ctx) ctx = document.createElement('canvas').getContext('2d');
  if (!family) family = getComputedStyle(document.documentElement).getPropertyValue('--f-form').trim() || 'sans-serif';
  if (!ctx) return t.length * 7;
  ctx.font = `${font} ${family}`;
  return ctx.measureText(t).width;
}
const P2 = (a: Pt[]) => a.map((p) => p[0].toFixed(1) + ' ' + p[1].toFixed(1));
const pth = (a: Pt[], close?: boolean) => 'M' + P2(a).join('L') + (close ? 'Z' : '');
const plen = (pts: Pt[]) => pts.slice(1).reduce((a, p, i) => a + Math.hypot(p[0] - pts[i][0], p[1] - pts[i][1]), 0);
export function along(pts: Pt[], t: number): Pt {
  const L = plen(pts) * t;
  let acc = 0;
  for (let i = 0; i < pts.length - 1; i++) {
    const l = Math.hypot(pts[i + 1][0] - pts[i][0], pts[i + 1][1] - pts[i][1]);
    if (acc + l >= L) { const u = l ? (L - acc) / l : 0; return [pts[i][0] + (pts[i + 1][0] - pts[i][0]) * u, pts[i][1] + (pts[i + 1][1] - pts[i][1]) * u]; }
    acc += l;
  }
  return pts[pts.length - 1];
}
function hull(pts: Pt[]) {
  const p = pts.slice().sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const cr = (o: Pt, a: Pt, b: Pt) => (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0]);
  const lo: Pt[] = [], up: Pt[] = [];
  for (const v of p) { while (lo.length >= 2 && cr(lo[lo.length - 2], lo[lo.length - 1], v) <= 0) lo.pop(); lo.push(v); }
  for (const v of p.reverse()) { while (up.length >= 2 && cr(up[up.length - 2], up[up.length - 1], v) <= 0) up.pop(); up.push(v); }
  return lo.slice(0, -1).concat(up.slice(0, -1));
}
const ov = (a: number[], b: number[]) => Math.max(0, Math.min(a[2], b[2]) - Math.max(a[0], b[0])) * Math.max(0, Math.min(a[3], b[3]) - Math.max(a[1], b[1]));

/** One drawing engine for one set of words. */
export function engine(W: Words) {
  const { PR, EX } = model(W.faces);
  const PARTS = W.parts, BUILD = W.build, STOPS = W.stops;
  const PBY = Object.fromEntries(PARTS.map((p) => [p.id, p]));
  const PIPES = PIPES0.map((p) => ({ ...p, cap: W.pipeCaps[p.id] ?? p.id }));
  const PIPE = Object.fromEntries(PIPES.map((p) => [p.id, p]));
  let VW = VIEWS.iso;
  const RAW = (p: V3) => VW.raw(p);
  const buildOf = (id: string) => (id === 'pipes' ? 0 : BUILD.findIndex((b) => b.parts.includes(id)));
  const liftOf = (part: string) => (!PBY[part] ? 0 : LIFT[PBY[part].layer]);
  const offOf = (part: string): V3 | 0 => { const l = liftOf(part); if (!l && !SIDE[part]) return 0; const sd = SIDE[part] || [0, 0, 0]; return [sd[0], l, sd[2]]; };

  const faces = (pr: Extract<Prim, { t: 'box' }>) => {
    const [x0, x1, y0, y1, z0, z1] = pr.b;
    return [
      { n: [0, 1, 0] as V3, p: [[x0, y1, z0], [x1, y1, z0], [x1, y1, z1], [x0, y1, z1]] as V3[] },
      { n: [1, 0, 0] as V3, p: [[x1, y0, z0], [x1, y1, z0], [x1, y1, z1], [x1, y0, z1]] as V3[] },
      { n: [0, 0, 1] as V3, p: [[x0, y0, z1], [x1, y0, z1], [x1, y1, z1], [x0, y1, z1]] as V3[] }
    ];
  };
  const ring = (pr: Extract<Prim, { t: 'cyl' }>, y: number) => { const pts: V3[] = []; for (let i = 0; i < 36; i++) { const t = (i / 36) * Math.PI * 2; pts.push([pr.c[0] + pr.r * Math.cos(t), y, pr.c[1] + pr.r * Math.sin(t)]); } return pts; };
  function points(pr: Prim): V3[] {
    if (pr.t === 'box') { const [x0, x1, y0, y1, z0, z1] = pr.b; const o: V3[] = []; [x0, x1].forEach((x) => [y0, y1].forEach((y) => [z0, z1].forEach((z) => o.push([x, y, z])))); return o; }
    if (pr.t === 'sph') return [[pr.p[0] - pr.r, pr.p[1], pr.p[2]], [pr.p[0] + pr.r, pr.p[1], pr.p[2]], [pr.p[0], pr.p[1] + pr.r, pr.p[2]], [pr.p[0], pr.p[1] - pr.r, pr.p[2]]];
    return ring(pr, pr.a0).concat(ring(pr, pr.a1));
  }
  function centre(pr: Prim): V3 {
    if (pr.t === 'box') { const b = pr.b; return [(b[0] + b[1]) / 2, (b[2] + b[3]) / 2, (b[4] + b[5]) / 2]; }
    if (pr.t === 'sph') return pr.p;
    return [pr.c[0], (pr.a0 + pr.a1) / 2, pr.c[1]];
  }

  const fitCache: Record<string, Fit> = {};
  function fit(parts: string[], area: number[], exploded: boolean): Fit {
    const key = VW.name + parts.join(',') + area.join(',') + (exploded ? 'x' : '');
    if (fitCache[key]) return fitCache[key];
    let x0 = 1e9, x1 = -1e9, y0 = 1e9, y1 = -1e9;
    const add = (p: V3) => { const r = RAW(p); x0 = Math.min(x0, r[0]); x1 = Math.max(x1, r[0]); y0 = Math.min(y0, r[1]); y1 = Math.max(y1, r[1]); };
    PR.forEach((pr) => { if (!parts.includes(pr.part)) return; const o = exploded ? offOf(pr.part) : 0, d: V3 = Array.isArray(o) ? o : [0, o, 0]; points(pr).forEach((p) => add([p[0] + d[0], p[1] + d[1], p[2] + d[2]])); });
    if (parts.includes('pipes')) PIPES.forEach((pp) => pp.pts.forEach(([x, z]) => add([x, 0, z])));
    const s = Math.min((area[2] - area[0]) / (x1 - x0), (area[3] - area[1]) / (y1 - y0));
    return (fitCache[key] = { s, ox: (area[0] + area[2]) / 2 - (s * (x0 + x1)) / 2, oy: (area[1] + area[3]) / 2 - (s * (y0 + y1)) / 2 });
  }
  const scr = (F: Fit, p: V3, dy?: V3 | number): Pt => { const d: V3 = Array.isArray(dy) ? dy : [0, dy || 0, 0], r = RAW([p[0] + d[0], p[1] + d[1], p[2] + d[2]]); return [F.ox + F.s * r[0], F.oy + F.s * r[1]]; };
  const dyOf = (part: string, k: K) => (k.exploded ? offOf(part) : 0);

  function drawPrim(pr: Prim, F: Fit, k: K) {
    const dy = dyOf(pr.part, k), set = TONES[pr.mat] || TONES.own, tint = tintable.includes(pr.mat);
    const sel = tint && k.sel === pr.part, hot = tint && !!k.hot && k.hot.includes(pr.part);
    const fc = (t: number) => (hot ? 'm-hl-' + t : sel ? 'm-sel-' + t : set[t]);
    if (pr.t === 'sph') { const c = scr(F, pr.p, dy); return `<circle cx="${c[0].toFixed(1)}" cy="${c[1].toFixed(1)}" r="${(pr.r * F.s).toFixed(1)}" class="${fc(0)} gd-e"/>`; }
    if (pr.t === 'cyl') {
      const A = ring(pr, pr.a0).map((p) => scr(F, p, dy)), B = ring(pr, pr.a1).map((p) => scr(F, p, dy));
      return `<path d="${pth(hull(A.concat(B)), true)}" class="${fc(1)} gd-e"/><path d="${pth(B, true)}" class="${fc(0)} gd-e"/>`;
    }
    return faces(pr).map((f) => { const t = toneOf(f.n); return `<path d="${pth(f.p.map((p) => scr(F, p, dy)), true)}" class="${fc(t)} gd-e${t === 0 && pr.mat === 'own' ? ' gd-top' : ''}"/>`; }).join('');
  }
  function faceSvg(ex: Extra, F: Fit, k: K) {
    if (VW !== VIEWS.iso) return '';
    const dy = dyOf(ex.part, k), o = scr(F, ex.o3, dy), u = scr(F, [ex.o3[0] + ex.u3[0], ex.o3[1] + ex.u3[1], ex.o3[2] + ex.u3[2]], dy), v = scr(F, [ex.o3[0] + ex.v3[0], ex.o3[1] + ex.v3[1], ex.o3[2] + ex.v3[2]], dy);
    const zs = F.s * (k.zoom || 1) * (k.phone ? 0.62 : 1);
    let svg = ex.svg.replace(/<text([^>]*)font-size:([\d.]+)px([^>]*)>([^<]*)<\/text>/g, (m0, _a, sz) => (+sz * zs >= 9 ? m0 : ''));
    svg = svg.replace('%C2%', k.broke ? 'cbad' : 'cok');
    svg = svg.replace('%SPIN%', ex.spin && !k.reduced ? `<animateTransform attributeName="transform" type="rotate" from="0 ${ex.spin[0]} ${ex.spin[1]}" to="360 ${ex.spin[0]} ${ex.spin[1]}" dur="6s" repeatCount="indefinite"/>` : '');
    return `<g transform="matrix(${(u[0] - o[0]).toFixed(4)} ${(u[1] - o[1]).toFixed(4)} ${(v[0] - o[0]).toFixed(4)} ${(v[1] - o[1]).toFixed(4)} ${o[0].toFixed(2)} ${o[1].toFixed(2)})">${svg}</g>`;
  }
  function partBox(id: string, F: Fit, k: K) {
    let x0 = 1e9, x1 = -1e9, y0 = 1e9, y1 = -1e9;
    PR.forEach((pr) => { if (pr.part !== id) return; const dy = dyOf(id, k); points(pr).forEach((p) => { const c = scr(F, p, dy); x0 = Math.min(x0, c[0]); x1 = Math.max(x1, c[0]); y0 = Math.min(y0, c[1]); y1 = Math.max(y1, c[1]); }); });
    return { x0, x1, y0, y1, cx: (x0 + x1) / 2, cy: (y0 + y1) / 2 };
  }
  const pipeScreen = (pp: Pipe, F: Fit) => pp.pts.map(([x, z]) => scr(F, [x, pp.y || 1, z]));

  /* paths: a rounded tube with chevrons pointing the way things travel */
  function pipeSvg(pp: Pipe, F: Fit, k: K) {
    const pts = pipeScreen(pp, F), d = pth(pts), on = !!k.activePipes?.includes(pp.id), fresh = !!k.freshPipes?.includes(pp.id);
    let s = `<g class="L-pipe pipe ${on ? 'on' : ''} ${pp.c === 'p' ? 'penp' : pp.c === 'r' ? 'redp' : ''}"><path d="${d}" class="tube ${fresh ? 'dr' : ''}" pathLength="1"/><path d="${d}" class="tube-in"/>`;
    for (let i = 0; i < pts.length - 1; i++) {
      const [a, b] = [pts[i], pts[i + 1]], L = Math.hypot(b[0] - a[0], b[1] - a[1]);
      if (L < 18) continue;
      const ux = (b[0] - a[0]) / L, uy = (b[1] - a[1]) / L, n = Math.max(1, Math.floor(L / 40));
      for (let j = 1; j <= n; j++) {
        const t = j / (n + 1), cx = a[0] + (b[0] - a[0]) * t, cy = a[1] + (b[1] - a[1]) * t, w = 2.6;
        s += `<path d="M${(cx - ux * w - uy * w).toFixed(1)} ${(cy - uy * w + ux * w).toFixed(1)}L${(cx + ux * w * 0.6).toFixed(1)} ${(cy + uy * w * 0.6).toFixed(1)}L${(cx - ux * w + uy * w).toFixed(1)} ${(cy - uy * w - ux * w).toFixed(1)}" class="chev ${fresh ? 'fd' : ''}" style="--dl:400ms"/>`;
      }
    }
    return s + '</g>';
  }
  const capW = (text: string) => tw(text, '600 11px') + 14;
  function capsule(text: string, c: Cap, x: number, y: number) {
    const w = capW(text);
    return `<g class="capsule ${capCls[c] || 'cap-n'}" transform="translate(${x.toFixed(1)} ${y.toFixed(1)})"><rect x="${(-w / 2).toFixed(1)}" y="-9" width="${w.toFixed(1)}" height="18" rx="9"/><text x="0" y="4" text-anchor="middle">${esc(text)}</text></g>`;
  }
  function travelling(pp: Pipe, F: Fit, k: K) {
    const pts = pipeScreen(pp, F), mid = along(pts, 0.5);
    if (k.reduced) return capsule(pp.cap, pp.c, mid[0], mid[1]);
    const w = capW(pp.cap), dur = Math.max(1.8, plen(pts) / 60);
    return `<g class="capsule ${capCls[pp.c]}"><rect x="${(-w / 2).toFixed(1)}" y="-9" width="${w.toFixed(1)}" height="18" rx="9"/><text x="0" y="4" text-anchor="middle">${esc(pp.cap)}</text><animateMotion dur="${dur.toFixed(1)}s" repeatCount="indefinite" path="${pth(pts)}"/></g>`;
  }
  const depth = (list: Prim[]) => { let a: V3 = [0, 0, 0]; list.forEach((pr) => { const c = centre(pr); a = [a[0] + c[0], a[1] + c[1], a[2] + c[2]]; }); return dot(a.map((x) => x / list.length) as V3, VW.V); };

  /* the drawing sheet: faint construction grid on the ground */
  function gridSvg(F: Fit) {
    let d = '';
    for (let x = -20; x <= 240; x += 20) { const a = scr(F, [x, -8, -100]), b = scr(F, [x, -8, 320]); d += `M${a[0].toFixed(1)} ${a[1].toFixed(1)}L${b[0].toFixed(1)} ${b[1].toFixed(1)}`; }
    for (let z = -100; z <= 320; z += 20) { const a = scr(F, [-20, -8, z]), b = scr(F, [240, -8, z]); d += `M${a[0].toFixed(1)} ${a[1].toFixed(1)}L${b[0].toFixed(1)} ${b[1].toFixed(1)}`; }
    return `<path d="${d}" class="grid"/>`;
  }

  function labelPill(text: string, x: number, y: number, id: string | null, cls: string) {
    const w = tw(text) + 18;
    return `<g class="lab ${cls}" ${id ? `data-p="${id}"` : ''}><rect x="${(x - w / 2).toFixed(1)}" y="${(y - 11).toFixed(1)}" width="${w.toFixed(1)}" height="22" rx="11"/><text x="${x.toFixed(1)}" y="${(y + 4).toFixed(1)}" text-anchor="middle">${esc(text)}</text></g>`;
  }

  /* the whole model: grid, base and line, paths, then parts far to near */
  function modelSvg(F: Fit, k: K) {
    const want = (id: string) => (id === 'pipes' || id === 'plate' || k.st.layers.part) && (k.build == null || buildOf(id) <= k.build);
    let s = gridSvg(F);
    const groups: Record<string, Prim[]> = {};
    PR.forEach((pr) => { if (!want(pr.part)) return; (groups[pr.part] = groups[pr.part] || []).push(pr); });
    const fresh = (id: string) => k.build != null && k.anim === buildOf(id);
    // the newest part's footprint: a construction line drawn first
    if (k.build != null && k.anim != null) BUILD[k.anim].parts.forEach((id) => {
      const pts: Pt[] = [];
      (groups[id] || []).forEach((pr) => points(pr).forEach((p) => pts.push(scr(F, [p[0], 0, p[2]]))));
      if (pts.length) s += `<path d="${pth(hull(pts), true)}" class="guide dr" pathLength="1" style="--du:300ms"/>`;
    });
    if (groups.plate) {
      s += `<g class="${fresh('plate') ? 'drop' : ''}" style="--dl:200ms">${groups.plate.map((pr) => drawPrim(pr, F, k)).join('')}<path d="${pth(BOUND.map((p) => scr(F, p)))}" class="boundary"/>`;
      if (k.labels && !k.phone) { const c = scr(F, [204, -8, 16]); s += labelPill('Mandate', c[0] + 40, c[1] + 8, null, 'plate L-lab'); }
      s += '</g>';
    }
    if (k.exploded) {
      PARTS.forEach((p) => {
        if (!liftOf(p.id) || !groups[p.id]) return;
        const pts: Pt[] = [];
        groups[p.id].forEach((pr) => points(pr).forEach((q2) => pts.push(scr(F, [q2[0], 0, q2[2]]))));
        const Hh = hull(pts), b = partBox(p.id, F, k);
        s += `<path d="${pth(Hh, true)}" class="foot"/><path d="M${b.cx.toFixed(1)} ${b.y1.toFixed(1)}L${(Hh.reduce((m, q2) => m + q2[0], 0) / Hh.length).toFixed(1)} ${(Hh.reduce((m, q2) => m + q2[1], 0) / Hh.length).toFixed(1)}" class="trail"/>`;
      });
    }
    const pipesOn = k.st.layers.pipe && !k.exploded;
    if (pipesOn) PIPES.forEach((pp) => { if (!groups[pp.from] || !groups[pp.to]) return; s += pipeSvg(pp, F, { ...k, freshPipes: k.anim != null && (fresh(pp.from) || fresh(pp.to)) ? [pp.id] : [] }); });
    const ON_SOL = ['squads', 'signers']; // these sit on Solana, so they always draw after it
    Object.keys(groups)
      .filter((id) => id !== 'plate')
      .sort((a, b) => (a === 'solana' && ON_SOL.includes(b) ? -1 : b === 'solana' && ON_SOL.includes(a) ? 1 : depth(groups[b]) - depth(groups[a])))
      .forEach((id) => {
        const list = groups[id].slice().sort((a, b) => dot(centre(b), VW.V) - dot(centre(a), VW.V)), p = PBY[id];
        s += `<g class="prt ${fresh(id) ? 'drop' : ''} ${k.sel === id ? 'is-sel' : ''}" style="--dl:250ms" data-p="${id}" tabindex="0" role="button" aria-label="${esc(p.name)}, ${esc(KIND[p.kind].toLowerCase())}">${list.map((pr) => drawPrim(pr, F, k)).join('')}${EX.filter((e) => e.part === id).map((e) => faceSvg(e, F, k)).join('')}</g>`;
      });
    if (pipesOn && k.st.layers.cap && k.moving) k.moving.forEach((id) => { const pp = PIPE[id]; if (pp && groups[pp.from] && groups[pp.to]) s += `<g class="L-cap">${travelling(pp, F, k)}</g>`; });
    return s;
  }

  /* labels: a white pill with the short name, on the clearest side of its part, never over another label or part */
  function labels(F: Fit, k: K, ids: string[], textOf?: (id: string) => string) {
    const boxes = Object.fromEntries(ids.map((id) => [id, partBox(id, F, k)]));
    const obst = Object.entries(boxes).map(([id, b]) => ({ id, r: [b.x0 + 4, b.y0 + 4, b.x1 - 4, b.y1 - 4] }));
    if (k.noteBox) obst.push({ id: '_note', r: k.noteBox });
    const placed: number[][] = [];
    let s = '';
    LORDER.filter((id) => ids.includes(id)).forEach((id) => {
      const an = ANCHOR[id], a = scr(F, an[0], dyOf(id, k)), name = textOf ? textOf(id) : PBY[id].name, w = tw(name) + 18, hh = 22;
      const sides = { u: [0, -1], d: [0, 1], l: [-1, 0], r: [1, 0] } as const, pref = an[1];
      const cands: { x: number; y: number; pen: number; r?: number[]; cost?: number }[] = [];
      ([pref, 'u', 'r', 'l', 'd'] as const).forEach((sd, si) => [18, 34, 54, 80].forEach((off, oi) => { const v = sides[sd]; cands.push({ x: a[0] + v[0] * (off + w / 2), y: a[1] + v[1] * off, pen: si * 40 + oi * 25 + (sd === pref ? 0 : 30) }); }));
      let best: { x: number; y: number; r: number[]; cost: number } | null = null;
      cands.forEach((c) => {
        const r = [c.x - w / 2 - 3, c.y - hh / 2 - 3, c.x + w / 2 + 3, c.y + hh / 2 + 3];
        let cost = c.pen;
        placed.forEach((p) => (cost += ov(r, p) * 60));
        obst.forEach((o) => (cost += ov(r, o.r) * (o.id === id ? 0.6 : o.id === '_note' ? 60 : 40)));
        if (r[0] < 4 || r[2] > SW - 4 || r[1] < 4 || r[3] > SH - 4) cost += 1e6;
        if (!best || cost < best.cost) best = { x: c.x, y: c.y, r, cost };
      });
      const b = best as unknown as { x: number; y: number; r: number[] };
      placed.push(b.r);
      const sel = k.sel === id, hot = !!k.hot?.includes(id);
      const ex = Math.max(b.x - w / 2, Math.min(b.x + w / 2, a[0])), ey = Math.max(b.y - 11, Math.min(b.y + 11, a[1]));
      if (Math.hypot(ex - a[0], ey - a[1]) > 6) s += `<path d="M${ex.toFixed(1)} ${ey.toFixed(1)}L${a[0].toFixed(1)} ${a[1].toFixed(1)}" class="lead L-lab"/><circle cx="${a[0].toFixed(1)}" cy="${a[1].toFixed(1)}" r="2.2" class="leadd L-lab"/>`;
      s += labelPill(name, b.x, b.y, id, `L-lab ${sel ? 'on' : ''} ${hot ? 'hot' : ''} ${k.use ? 'use' : ''}`);
    });
    return s;
  }
  function numbers(F: Fit, k: K, ids: string[]) {
    return ids.map((id) => { const b = partBox(id, F, k), on = k.sel === id || !!k.hot?.includes(id); return `<g class="lab num ${on ? 'on' : ''} L-lab" data-p="${id}"><circle cx="${b.cx.toFixed(1)}" cy="${(b.y0 - 14).toFixed(1)}" r="15"/><text x="${b.cx.toFixed(1)}" y="${(b.y0 - 7.5).toFixed(1)}" text-anchor="middle">${PBY[id].no}</text></g>`; }).join('');
  }

  /* ---------- the sheet for each tab ---------- */
  const ALL = ['plate'].concat(PARTS.map((p) => p.id), ['pipes']);
  const fitFor = (s: St) => fit(ALL, s.tab === 'whole' && s.exploded ? [24, 92, 596, 404] : [24, 30, 596, 408], s.tab === 'whole' && s.exploded);
  function routeFor(n: number, F: Fit) { const s0 = STOPS[n - 1], id = s0.route || s0.pipes[s0.pipes.length - 1]; return id ? pipeScreen(PIPE[id], F) : null; }
  function stopPoint(n: number, F: Fit, k: K): Pt {
    const r = routeFor(n, F);
    if (r) return r[r.length - 1];
    const b = partBox(STOPS[n - 1].p, F, k);
    return [b.cx, b.y0 - 2];
  }

  /** The drawing for a state; note: whether the page shows a note over the drawing (labels keep clear of it). */
  function sheet(s: St, o: { phone: boolean; reduced: boolean; note: boolean; label: string }) {
    VW = VIEWS[s.view];
    const F = fitFor(s);
    const k: K = { phone: o.phone, reduced: o.reduced, vb: vb(s), st: s, sel: s.sel, labels: s.layers.lab, zoom: s.zoom, noteBox: !o.phone && o.note ? [0, 0, 318, 96] : null };
    let ids: string[] = [];
    if (s.tab === 'build') {
      k.build = s.step; k.anim = s.anim;
      const conn = PIPES.filter((pp) => buildOf(pp.from) <= s.step && buildOf(pp.to) <= s.step && (BUILD[s.step].parts.includes(pp.from) || BUILD[s.step].parts.includes(pp.to))).map((pp) => pp.id);
      k.activePipes = conn; k.moving = conn; k.hot = BUILD[s.step].parts;
      ids = PARTS.filter((p) => buildOf(p.id) <= s.step).map((p) => p.id);
    } else if (s.tab === 'life') {
      const s0 = STOPS[s.station - 1];
      k.hot = [s0.p]; k.activePipes = s0.pipes; k.broke = !!s0.broke;
      k.moving = s0.pipes.filter((id) => id !== (s0.route || s0.pipes[s0.pipes.length - 1]));
      ids = PARTS.map((p) => p.id);
    } else if (s.tab === 'use') {
      k.use = true; k.moving = []; ids = PARTS.map((p) => p.id);
    } else {
      k.exploded = s.exploded; k.moving = []; ids = PARTS.map((p) => p.id);
    }
    let body = modelSvg(F, k);
    if (s.tab === 'life' && s.layers.cap) { const s0 = STOPS[s.station - 1], at = stopPoint(s.station, F, k); body += `<g class="L-cap" id="lcap">${capsule(s0.cap[0], s0.cap[1], at[0], at[1])}</g>`; }
    if (s.layers.lab && ids.length) body += o.phone ? numbers(F, k, ids) : labels(F, k, ids, s.tab === 'use' ? (id) => PBY[id].act : undefined);
    const cls = ['sheet-svg', o.phone ? 'phone' : '', 'v-' + s.view].concat((Object.keys(s.layers) as (keyof Layers)[]).filter((l) => !s.layers[l]).map((l) => 'no-' + l)).join(' ');
    return `<svg class="${cls}" viewBox="${k.vb.join(' ')}" preserveAspectRatio="xMidYMid meet" role="img" aria-label="${esc(o.label)}">${body}</svg>`;
  }
  function vb(s: St) {
    const w = SW / s.zoom, hh = SH / s.zoom, cx = s.cx == null ? SW / 2 : s.cx, cy = s.cy == null ? SH / 2 : s.cy;
    const x = Math.max(0, Math.min(SW - w, cx - w / 2)), y = Math.max(0, Math.min(SH - hh, cy - hh / 2));
    return [+x.toFixed(1), +y.toFixed(1), +w.toFixed(1), +hh.toFixed(1)];
  }
  /** The route the stop's capsule travels, in drawing units, for the forward move between stops. */
  function route(s: St, n: number) { VW = VIEWS[s.view]; return routeFor(n, fitFor(s)); }
  return { sheet, vb, route, buildOf, PBY, plen };
}
