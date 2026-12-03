// The platform contrast gate (decision D21): reads a tokens.json written by build-tokens.mjs (resolved per theme),
// converts OKLCH or hex to 8-bit sRGB, computes the WCAG 2.2 ratio without rounding, and fails on a miss or on a
// value that escapes the sRGB gamut, in both themes. Also fails when a tier 3 token reaches into tier 1 (a {color.*}
// reference in component.tokens.json). The pair list is the research console's check-contrast.mjs as it stood when
// the tokens moved here; a console that consumes the platform tokens runs this over its own build:
//   node <repo>/platform/design/scripts/check-contrast.mjs [path/to/tokens.json] [--brand <file>]   (default: platform/design/build)
// A brand build (build-tokens.mjs --brand) is checked the same way, in both themes, whatever its default; pass the same
// --brand file here to also hold the brand's component-tier groups (and their paper/night variants) to the tier 1 rule.
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const argv = process.argv.slice(2);
const bi = argv.indexOf('--brand');
const brandFile = bi >= 0 ? argv.splice(bi, 2)[1] : null;
const file = argv[0] ? resolve(argv[0]) : new URL('../build/tokens.json', import.meta.url);
const T = JSON.parse(readFileSync(file, 'utf8'));

const oklchToRgb = (L, C, H) => {
  const h = (H * Math.PI) / 180;
  const a = C * Math.cos(h), b = C * Math.sin(h);
  const l_ = L + 0.3963377774 * a + 0.2158037573 * b;
  const m_ = L - 0.1055613458 * a - 0.0638541728 * b;
  const s_ = L - 0.0894841775 * a - 1.2914855480 * b;
  const l = l_ ** 3, m = m_ ** 3, s = s_ ** 3;
  const lin = [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s,
  ];
  return lin.map((c) => {
    if (c < -0.0005 || c > 1.0005) throw new Error(`gamut escape: oklch(${L} ${C} ${H}) linear ${lin.map((x) => x.toFixed(4)).join(' ')}`);
    const v = Math.min(1, Math.max(0, c));
    const g = v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055;
    return Math.round(g * 255);
  });
};
const toRgb = (v) => {
  if (typeof v !== 'string') throw new Error(`not a colour: ${JSON.stringify(v)}`);
  let m = v.match(/^oklch\(\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)\s*\)$/);
  if (m) return oklchToRgb(+m[1], +m[2], +m[3]);
  m = v.match(/^#([0-9a-f]{6})$/i);
  if (m) return [0, 2, 4].map((i) => parseInt(m[1].slice(i, i + 2), 16));
  throw new Error(`unparsed colour: ${v}`);
};
const lum = ([r, g, b]) => [r, g, b]
  .map((c) => { c /= 255; return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; })
  .reduce((y, c, i) => y + c * [0.2126, 0.7152, 0.0722][i], 0);
const ratio = (a, b) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05);

// Resolves a dotted name; a group's own value is its DEFAULT key; bg.n1..n5 are the neutral steps.
const get = (t, name) => {
  const nm = name.match(/^bg\.n([1-5])$/);
  if (nm) return t.color.neutral[nm[1]];
  let cur = t;
  for (const p of name.split('.')) { cur = cur?.[p]; if (cur === undefined) throw new Error(`missing token ${name}`); }
  if (cur && typeof cur === 'object') cur = cur.DEFAULT;
  if (typeof cur !== 'string') throw new Error(`no value for ${name}`);
  return cur;
};

const S = ['accent', 'success', 'warning', 'danger', 'info'];
const pairs = (t) => [
  ...[1, 2, 3, 4, 5].flatMap((n) => [['fg', `bg.n${n}`, 4.5], ['fg.muted', `bg.n${n}`, 4.5]]),
  ...[1, 2, 3].flatMap((n) => [['border', `bg.n${n}`, 3], ['border.hover', `bg.n${n}`, 3], ['solid.neutral', `bg.n${n}`, 3]]),
  ['ring', 'bg.app', 3], ['ring', 'bg.subtle', 3], ['fg', 'bg.mark', 4.5],
  ...S.flatMap((s) => [
    ['ring', `solid.${s}`, 3], [`solid.${s}.contrast`, `solid.${s}`, 4.5], [`solid.${s}.contrast`, `solid.${s}.hover`, 4.5],
    ...[1, 2, 3].flatMap((n) => [[`fg.${s}`, `bg.n${n}`, 4.5], [`solid.${s}`, `bg.n${n}`, 3], [`border.${s}`, `bg.n${n}`, 3]]),
    [`fg.${s}`, `bg.${s}.subtle`, 4.5], [`fg.${s}`, `bg.${s}`, 4.5],
  ]),
  ...Object.keys(t.kind).flatMap((k) => [1, 2, 3].map((n) => [`kind.${k}`, `bg.n${n}`, 3])),
  ['tooltip.fg', 'tooltip.bg', 4.5], ['tooltip.fg.muted', 'tooltip.bg', 4.5], ['sidebar.count.fg', 'sidebar.count.bg', 4.5],
  // Buttons: every rest face and every fill face the label sits on; the tool's on state; the link underline and the
  // optional hard card shadow as marks on the paper surfaces.
  ['btn.primary.fg', 'btn.primary.bg', 4.5], ['btn.primary.fill.fg', 'btn.primary.fill', 4.5], ['btn.accent.fg', 'btn.accent.bg', 4.5], ['btn.accent.fill.fg', 'btn.accent.fill', 4.5], ['btn.neutral.fill.fg', 'btn.neutral.fill', 4.5],
  ['btn.danger.fill.fg', 'btn.danger.fill', 4.5], ['btn.danger-solid.fill.fg', 'btn.danger-solid.fill', 4.5], ['btn.ghost.fill.fg', 'btn.ghost.fill', 4.5],
  ['fg.danger', 'btn.ghost.fill', 4.5], ['fg.muted', 'btn.ghost.fill', 4.5], ['tool.on.fg', 'tool.on.bg', 4.5], ['ring', 'btn.primary.bg', 3],
  // A neutral button's hairline is decoration (its label and filled face identify it, WCAG 1.4.11 asks nothing of it),
  // so btn.border is not held to 3:1; the field and checkbox edge (border, border.hover) still are, above.
  ...[1, 2, 3].flatMap((n) => [['tool.border.hover', `bg.n${n}`, 3], ['link.hover', `bg.n${n}`, 4.5], ['card.shadow', `bg.n${n}`, 3]]),
  // Illustration palette (guide/study): the one lettering token on the two surfaces a drawing can letter on, and the
  // red accent as a meaningful mark (the stop button, Reject) on the drawing's ground and floor.
  ['illo.label', 'illo.ground', 4.5], ['illo.label', 'illo.floor', 4.5], ['illo.red.2', 'illo.ground', 3], ['illo.red.2', 'illo.floor', 3],
];

let bad = 0, count = 0, worst = {};
const tier1 = (readFileSync(new URL('../tokens/component.tokens.json', import.meta.url), 'utf8').match(/\{color\./g) ?? []).length;
if (tier1) { bad++; console.error(`component.tokens.json: ${tier1} tier 1 references`); }
if (brandFile) {
  const tier3 = Object.keys(JSON.parse(readFileSync(new URL('../tokens/component.tokens.json', import.meta.url), 'utf8'))).filter((k) => !k.startsWith('$'));
  const B = JSON.parse(readFileSync(resolve(brandFile), 'utf8'));
  for (const scope of [B, B.paper ?? {}, B.night ?? {}]) for (const g of tier3) {
    const n = (JSON.stringify(scope[g] ?? {}).match(/\{color\./g) ?? []).length;
    if (n) { bad++; console.error(`${brandFile}: ${n} tier 1 references in component group ${g}`); }
  }
}
for (const theme of ['paper', 'night']) {
  for (const [fg, bg, min] of pairs(T[theme])) {
    count++;
    let r;
    try { r = ratio(toRgb(get(T[theme], fg)), toRgb(get(T[theme], bg))); }
    catch (e) { bad++; console.error(`${theme} ${fg} on ${bg}: ${e.message}`); continue; }
    if (!(r >= min)) { bad++; console.error(`${theme} ${fg} on ${bg}: ${r.toFixed(3)} < ${min}`); }
    if (!worst[theme] || r - min < worst[theme].margin) worst[theme] = { fg, bg, r, min, margin: r - min };
  }
}
for (const [theme, w] of Object.entries(worst)) console.log(`${theme}: tightest pair ${w.fg} on ${w.bg} = ${w.r.toFixed(3)} (needs ${w.min})`);
console.log(`${count} pairs, ${bad} failures`);
process.exit(bad ? 1 : 0);
