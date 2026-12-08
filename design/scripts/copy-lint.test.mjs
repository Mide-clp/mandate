import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, mkdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { lintSource, isProse } from './copy-lint.mjs';

const kinds = (f) => f.map((x) => `${x.line}:${x.kind}:${x.rule ?? x.words}`);

test('Svelte: template text, prose attributes and strings in expressions, with their lines', () => {
  const src = [
    '<script lang="ts">',
    "  import { fill } from './x';", // An import line is code.
    "  const title = 'Your closed trades';",
    "  let cls = 'bar fill';", // A class list is code.
    '</script>',
    '',
    '<div class="fill route">', // Class values are code.
    '  <p>You lost money in this period.</p>',
    '  <Tip label="The median trade" />',
    '  <span>{ok ? \'Every fill checked\' : n}</span>',
    '  <!-- a fill in a comment is not shown -->',
    '</div>',
    '<style>.fill { position: absolute; }</style>',
  ].join('\n');
  assert.deepEqual(kinds(lintSource('a.svelte', src)), ['3:banned:closed trade', '8:banned:this period', '9:banned:median', '10:banned:fill']);
});

test('text runs continue through inline tags and components and break at block tags', () => {
  const words = (n) => Array.from({ length: n }, (_, i) => `word${i}`).join(' ');
  const long = `<p>${words(14)} <b>bold</b> <Term slug="x">term</Term> ${words(12)}.</p>`;
  const f = lintSource('b.svelte', long);
  assert.equal(f.length, 1);
  assert.equal(f[0].kind, 'long');
  assert.equal(f[0].words, 28);
  const split = `<p>${words(14)}</p>\n<p>${words(14)}.</p>`;
  assert.deepEqual(lintSource('c.svelte', split), []);
  // A sentence break after a full stop, not inside 16.63.
  assert.deepEqual(lintSource('d.svelte', `<p>You lost 16.63 SOL on ${words(20)}. ${words(20)}.</p>`), []);
});

test('TS copy files: literals, template literals with ${} as one word, ignores and comments', () => {
  const src = [
    '// a fill in a comment is not shown',
    "export const copy = {",
    "  title: 'What it cost, after costs',",
    '  sub: (n: number) => `Based on ${n} fills from the arrival price`,',
    "  key: 'help.position',", // A key is code.
    "  ok: 'Powered by CoinGecko API',", // The attribution stays.
    "  bad: 'The API answered',",
    "  // copy-lint-ignore: the voice file's own example",
    "  quoted: 'Not a round trip',",
    "  css: 'position: absolute; top: 0;',",
    '};',
  ].join('\n');
  assert.deepEqual(kinds(lintSource('copy.ts', src)), ['3:banned:before costs', '4:banned:fill', '4:banned:benchmark', '7:banned:API']);
});

test('check words are reported but marked check; --allow drops a rule', () => {
  const f = lintSource('e.ts', "const s = 'This figure is the typical trade.';");
  assert.deepEqual(kinds(f), ['1:check:figure']);
  assert.deepEqual(lintSource('f.ts', "const s = 'Every position you hold.';", { allow: ['position'] }), []);
  assert.deepEqual(lintSource('g.ts', "// copy-lint-ignore-file\nconst s = 'A fill';"), []);
});

test('Go: strings a reader sees, not logs, SQL, struct tags or wrapped errors', () => {
  const src = [
    'package note',
    'import "fmt"',
    'func f() {',
    '\tlog.Printf("fetch failed for %s", x)',
    '\t_ = db.Query(ctx, "SELECT id FROM fills WHERE n = 1")',
    '\treturn fmt.Errorf("read the route: %w", err)',
    '\ts := fmt.Sprintf("Based on %d tokens in the cohort.", n)',
    '}',
    'type T struct { A int `json:"a" db:"fill"` }',
  ].join('\n');
  assert.deepEqual(kinds(lintSource('n.go', src)), ['7:banned:cohort']);
});

test('isProse tells words from code', () => {
  for (const s of ['bar fill', 'row cell num', '/api/wallets', 'https://x.io/a b', '--fg-muted', 'a.b.c', '']) assert.equal(isProse(s), false, s);
  for (const s of ['Fill', 'Check this wallet', 'tokens you bought and sold', 'Done.']) assert.equal(isProse(s), true, s);
  assert.equal(isProse('reading', 'label'), true);
});

test('the command line: file:line output, exit 1 on banned or long, 0 with --warn', () => {
  const dir = mkdtempSync(join(tmpdir(), 'copy-lint-'));
  mkdirSync(join(dir, 'src', 'generated'), { recursive: true });
  writeFileSync(join(dir, 'src', 'A.svelte'), '<p>Every fill, checked.</p>\n');
  writeFileSync(join(dir, 'src', 'A.test.ts'), "const s = 'A fill';\n");
  writeFileSync(join(dir, 'src', 'generated', 'x.ts'), "const s = 'A fill';\n");
  const script = fileURLToPath(new URL('./copy-lint.mjs', import.meta.url));
  const run = (...a) => spawnSync(process.execPath, [script, ...a], { cwd: dir, encoding: 'utf8' });
  const r = run('src');
  assert.equal(r.status, 1, r.stderr);
  assert.match(r.stdout, /^src\/A\.svelte:1: banned: "fill"; write: trade$/m);
  assert.match(r.stdout, /copy-lint: 1 banned, 0 long, 0 to check, in 1 files/);
  assert.equal(run('--warn', 'src').status, 0);
  assert.equal(JSON.parse(run('--json', '--warn', 'src').stdout)[0].file, 'src/A.svelte');
});

test('verb senses are left alone: "fill in", "Reading your wallet"', () => {
  assert.deepEqual(lintSource('h.ts', "const a = 'The pages fill in once it answers.'; const b = 'Reading your wallet.';"), []);
  assert.deepEqual(kinds(lintSource('i.ts', "const a = 'The last reading was low.';")), ['1:check:reading']);
});

test('sentences: decimals do not end one; a heading and its line in two inline tags are two', () => {
  const words = (n) => Array.from({ length: n }, (_, i) => `w${i}`).join(' ');
  assert.equal(lintSource('j.svelte', `<p>You lost 16.63 SOL on ${words(24)}.</p>`)[0]?.words, 29);
  assert.deepEqual(lintSource('k.svelte', `<label><span>Check early when a price moves</span><span>If a token you hold moves ${words(16)}.</span></label>`), []);
});

test('Go: lowercase SQL and lowercase error strings are code', () => {
  const src = [
    'package x',
    'const q = `select endpoint, fetched_at from mandate.response where hash = $1 and x is null`',
    'var e = errors.New("names facts the recording never fetched")',
    'var s = "Replay mode shows what code computes."',
  ].join('\n');
  assert.deepEqual(kinds(lintSource('q.go', src)), ['4:banned:replay']);
});

test("CoinGecko's attribution: only the guide's forms, and no claim of endorsement", () => {
  const src = [
    'export const copy = {',
    "  a: 'Data provided by CoinGecko',",
    "  b: 'On-chain data provided by GeckoTerminal',",
    "  c: 'Data by CoinGecko',",
    "  d: 'Built in collaboration with CoinGecko',",
    "  e: 'CoinGecko is our official data partner',",
    "  f: 'Source: CoinGecko',",
    "  g: 'Price data by CoinGecko',",
    '};',
  ].join('\n');
  assert.deepEqual(kinds(lintSource('copy.ts', src)), ['4:banned:Data by CoinGecko', '5:banned:CoinGecko endorsement', '6:banned:CoinGecko endorsement']);
});
