// The brand build gate (npm run check:brand). It builds the platform tokens with and without a brand file into temp
// folders, and checks the brand path:
//   overrides and additions in the two themes; groups for each theme;
//   references that resolve against the merged tree; theme.default in CSS and JSON;
//   the copy of brand fonts; the contrast gate on each example brand;
//   and that a brand that changes nothing gives the plain build.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdtempSync, writeFileSync, readFileSync, readdirSync, existsSync, mkdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const build = join(here, 'scripts', 'build-tokens.mjs');
const contrast = join(here, 'scripts', 'check-contrast.mjs');
const tmp = mkdtempSync(join(tmpdir(), 'platform-design-brand-'));
process.on('exit', () => rmSync(tmp, { recursive: true, force: true }));

const run = (name, ...args) => {
  const out = join(tmp, name);
  execFileSync(process.execPath, [build, '--out', out, ...args], { stdio: 'pipe' });
  const read = (f) => readFileSync(join(out, f), 'utf8');
  return { out, css: read('tokens.css'), json: JSON.parse(read('tokens.json')), fonts: read('fonts.css') };
};
const brandFile = (name, obj) => { const f = join(tmp, `${name}.brand.json`); writeFileSync(f, JSON.stringify(obj)); return f; };
// The declarations inside the block of one selector in tokens.css.
const block = (css, selector) => {
  const i = css.indexOf(`${selector} {`);
  if (i < 0) return null;
  return css.slice(i, css.indexOf('\n}', i));
};
const decl = (blk, name) => blk?.match(new RegExp(`\\n  --${name}: ([^;]+);`))?.[1];
const fails = (...args) => spawnSync(process.execPath, [build, '--out', join(tmp, 'fail'), ...args], { encoding: 'utf8' });

const plain = run('plain');
const brandFontsDir = join(tmp, 'brand-fonts');
mkdirSync(brandFontsDir);
writeFileSync(join(brandFontsDir, 'placeholder-grotesk-var.woff2'), 'placeholder bytes, not a real font');

test('plain build: paper on :root, night under [data-theme="night"], no theme default', () => {
  assert.ok(block(plain.css, ':root'));
  assert.ok(block(plain.css, ':root[data-theme="night"]'));
  assert.equal(block(plain.css, ':root[data-theme="paper"]'), null);
  assert.ok(!plain.css.includes('--theme-default'));
  assert.deepEqual(Object.keys(plain.json), ['paper', 'night']);
});

test('a brand that changes nothing gives the plain build (plus the theme default)', () => {
  const b = run('empty', '--brand', brandFile('empty', {}));
  const body = (css) => css.split('\n').slice(1).filter((l) => !l.includes('--theme-default')).join('\n');
  assert.equal(body(b.css), body(plain.css));
  assert.equal(decl(block(b.css, ':root'), 'theme-default'), 'paper');
  const { default: def, paper, night } = b.json;
  assert.equal(def, 'paper');
  delete paper.theme; delete night.theme;
  assert.deepEqual({ paper, night }, plain.json);
  assert.equal(b.fonts.split('\n').slice(1).join('\n'), plain.fonts.split('\n').slice(1).join('\n'));
});

test('tare example: night default, overrides, additions, references, fonts', () => {
  const fontsOut = join(tmp, 'inst-fonts');
  const b = run('inst', '--brand', join(here, 'examples', 'tare.brand.json'), '--brand-fonts', brandFontsDir, '--fonts', fontsOut);
  const root = block(b.css, ':root'), paperBlk = block(b.css, ':root[data-theme="paper"]');
  // Theme default: night on :root, paper under its attribute, no night block. Machine-readable in CSS and JSON.
  assert.ok(paperBlk, 'paper block');
  assert.equal(block(b.css, ':root[data-theme="night"]'), null);
  assert.equal(decl(root, 'theme-default'), 'night');
  assert.equal(b.json.default, 'night');
  assert.equal(b.json.night.theme.default, 'night');
  assert.equal(decl(root, 'bg-app'), b.json.night.bg.app);
  assert.equal(decl(paperBlk, 'bg-app'), b.json.paper.bg.app);
  // An override for one theme (night neutral 1) goes through the reference bg.app. Paper does not change.
  assert.equal(b.json.night.bg.app, 'oklch(0.150 0.005 260)');
  assert.equal(b.json.paper.bg.app, plain.json.paper.bg.app);
  // Shared overrides and additions in the two themes.
  for (const t of ['paper', 'night']) {
    const j = b.json[t];
    assert.equal(j.radius.md, '2px');
    assert.equal(j.layout.figure, '720px');
    assert.equal(j.layout.notes, '280px');
    assert.equal(j.layout.prose, plain.json[t].layout.prose);
    assert.match(j.font.sans, /^'Placeholder Grotesk', Inter/);
    assert.equal(j.space.gutter, j.size['3']); // A brand reference to a platform token.
    assert.match(j.color.accent['9'], / 300\)$/); // A violet ladder for each theme.
    assert.notEqual(j.color.accent['9'], plain.json[t].color.accent['9']);
    assert.equal(j.solid.DEFAULT, j.color.accent['9']); // Each token that references it follows.
  }
  assert.equal(decl(root, 'layout-figure'), '720px');
  // Fonts: shared faces and brand faces, all copied.
  assert.match(b.fonts, /font-family: "Placeholder Grotesk";[^}]*url\(\/fonts\/placeholder-grotesk-var\.woff2\)/);
  assert.match(b.fonts, /font-family: "Inter"/);
  assert.deepEqual(readdirSync(fontsOut).sort(), ['inter-4.1-latin.woff2', 'jetbrains-mono-2.304-latin.woff2', 'placeholder-grotesk-var.woff2']);
  const c = spawnSync(process.execPath, [contrast, join(b.out, 'tokens.json'), '--brand', join(here, 'examples', 'tare.brand.json')], { encoding: 'utf8' });
  assert.equal(c.status, 0, c.stderr + c.stdout);
});

test('half-life example: paper default, new serif token, paper-only override, no font files', () => {
  const b = run('ledger', '--brand', join(here, 'examples', 'half-life.brand.json'));
  assert.ok(block(b.css, ':root[data-theme="night"]'));
  assert.equal(block(b.css, ':root[data-theme="paper"]'), null);
  assert.equal(decl(block(b.css, ':root'), 'theme-default'), 'paper');
  assert.equal(b.json.default, 'paper');
  assert.match(decl(block(b.css, ':root'), 'font-serif'), /^'Iowan Old Style', Georgia/);
  assert.equal(b.json.paper.text.body, '16px');
  assert.equal(b.json.paper.bg.app, 'oklch(0.990 0.004 240)');
  assert.equal(b.json.paper.layout.prose, '680px');
  for (const t of ['paper', 'night']) assert.equal(b.json[t].color.accent['9'], plain.json[t].color.warning['9']); // Amber by reference.
  assert.equal(b.json.night.bg.app, plain.json.night.bg.app);
  assert.ok(!existsSync(join(b.out, 'fonts')));
  const c = spawnSync(process.execPath, [contrast, join(b.out, 'tokens.json'), '--brand', join(here, 'examples', 'half-life.brand.json')], { encoding: 'utf8' });
  assert.equal(c.status, 0, c.stderr + c.stdout);
});

test('mandate example: paper default, teal accent in both themes, new pane measures', () => {
  const b = run('mandate', '--brand', join(here, 'examples', 'mandate.brand.json'));
  assert.equal(b.json.default, 'paper');
  assert.ok(block(b.css, ':root[data-theme="night"]'));
  for (const t of ['paper', 'night']) {
    assert.match(b.json[t].color.accent['9'], / 182\)$/);
    assert.equal(b.json[t].radius.md, '8px');
    assert.equal(b.json[t].layout.evidence, '420px');
  }
  const c = spawnSync(process.execPath, [contrast, join(b.out, 'tokens.json'), '--brand', join(here, 'examples', 'mandate.brand.json')], { encoding: 'utf8' });
  assert.equal(c.status, 0, c.stderr + c.stdout);
});

test('night default carries non-colour per-theme overrides into the paper block', () => {
  const b = run('pertheme', '--brand', brandFile('pertheme', {
    theme: { default: 'night' },
    size: { 4: { $value: '10px' } }, // A base token that others reference. space.gutter ({size.4}) follows it.
    night: { radius: { md: { $value: '0px' } } },
    paper: { radius: { md: { $value: '10px' } } },
    kind: { gate: { $value: '#334455' } }, // Shared: it drops the night extension of the platform.
  }));
  const root = block(b.css, ':root'), paperBlk = block(b.css, ':root[data-theme="paper"]');
  assert.equal(decl(root, 'radius-md'), '0px');
  assert.equal(decl(paperBlk, 'radius-md'), '10px');
  assert.equal(decl(root, 'space-gutter'), '10px');
  assert.equal(decl(root, 'kind-gate'), '#334455');
  assert.equal(decl(paperBlk, 'kind-gate'), '#334455'); // Colour tokens are always themed, so the two themes have the same value.
  assert.equal(b.json.night.kind.gate, '#334455');
});

test('a night-only override of a kind token beats its night extension', () => {
  const b = run('kind', '--brand', brandFile('kind', { night: { kind: { gate: { $value: '#ddeeff' } } } }));
  assert.equal(b.json.night.kind.gate, '#ddeeff');
  assert.equal(b.json.paper.kind.gate, plain.json.paper.kind.gate);
});

test('brand fonts can replace the shared faces', () => {
  const fontsOut = join(tmp, 'only-fonts');
  const b = run('only', '--brand', brandFile('only', {
    fonts: { shared: false, faces: [{ family: 'Placeholder Grotesk', file: 'placeholder-grotesk-var.woff2', weight: 400, style: 'normal' }] },
  }), '--brand-fonts', brandFontsDir, '--fonts', fontsOut);
  assert.ok(!b.fonts.includes('"Inter"'));
  assert.match(b.fonts, /"Placeholder Grotesk"; font-style: normal; font-weight: 400;/);
  assert.deepEqual(readdirSync(fontsOut), ['placeholder-grotesk-var.woff2']);
});

test('bad brand input fails the build', () => {
  assert.notEqual(fails('--brand', brandFile('bad-default', { theme: { default: 'dusk' } })).status, 0);
  const withFaces = brandFile('faces', { fonts: { faces: [{ family: 'X', file: 'missing.woff2', weight: 400 }] } });
  assert.match(fails('--brand', withFaces).stderr, /--brand-fonts/);
  assert.match(fails('--brand', withFaces, '--brand-fonts', brandFontsDir).stderr, /not found/);
  assert.notEqual(fails('--brand', brandFile('badref', { fg: { DEFAULT: { $value: '{color.nope.1}' } } })).status, 0);
});

test('a brand can excuse decorative pairs with a reason and report colours outside sRGB', () => {
  const soft = {
    border: { DEFAULT: { $value: 'oklch(0.93 0 0)' }, hover: { $value: 'oklch(0.90 0 0)' } },
    night: { border: { danger: { DEFAULT: { $value: 'oklch(0.70 0.40 30)' } } } },
  };
  const check = (name, obj) => {
    const f = brandFile(name, obj);
    const b = run(name, '--brand', f);
    return spawnSync(process.execPath, [contrast, join(b.out, 'tokens.json'), '--brand', f], { encoding: 'utf8' });
  };
  const strict = check('soft-strict', soft);
  assert.notEqual(strict.status, 0);
  assert.match(strict.stderr, /paper border on bg\.n1: .* < 3/);
  assert.match(strict.stderr, /colours outside sRGB/);
  assert.match(strict.stderr, /night border\.danger = oklch\(0\.70 0\.40 30\)/);

  const excused = check('soft-excused', { ...soft, $contrast: {
    decorative: [{ pairs: ['border', 'border.hover on bg.*', 'tool.border.hover'], reason: 'Hairlines; every field also has a filled face' }, { pairs: ['nothing.here'], reason: 'stale' }],
    gamut: 'warn',
  } });
  assert.equal(excused.status, 0, excused.stderr);
  assert.match(excused.stdout, /excused by .*:\n  paper border on bg\.n1: .* decorative: Hairlines; every field also has a filled face/);
  assert.match(excused.stdout, /pattern "nothing\.here" excused nothing/);
  assert.match(excused.stdout, /outside sRGB \(measured clipped\), reported only/);
  assert.match(excused.stdout, /failures, \d+ excused as decorative/);

  const noReason = check('soft-noreason', { ...soft, $contrast: { decorative: [{ pairs: ['border'] }], gamut: 'warn' } });
  assert.notEqual(noReason.status, 0);
  assert.match(noReason.stderr, /needs "pairs" and a "reason"/);
});
