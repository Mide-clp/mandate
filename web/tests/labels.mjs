// Draws every coin-page picture that prints words, over the shares and values that crowd them, and fails when one
// word sits on another or runs out of its picture. The inputs are made up here; nothing is read from a running Mandate.
// Usage: PLAYWRIGHT_FROM=<dir with node_modules/playwright> MANDATE_URL=http://localhost:5803 node tests/labels.mjs [shots dir]
import { createRequire } from 'node:module';
import path from 'node:path';
const require = createRequire(path.resolve(process.env.PLAYWRIGHT_FROM ?? '.') + '/');
const { chromium } = require('playwright');
const base = process.env.MANDATE_URL ?? 'http://localhost:5803';
const shots = process.argv[2];

const b = await chromium.launch();
let bad = 0;
for (const [w, h] of [[1440, 900], [390, 844]]) {
  const p = await b.newPage({ viewport: { width: w, height: h } });
  await p.goto(base + '/', { waitUntil: 'networkidle' });
  const out = await p.evaluate(async () => {
    const K = await import('/src/lib/research/iso.ts');
    await import('/src/lib/styles/coinpage.css');
    const host = document.createElement('div');
    host.className = 'cp';
    host.style.cssText = 'position:absolute;left:0;top:0;width:100%;background:var(--paper);z-index:99999';
    document.body.append(host);
    const shares = [[1, 2], [2, 1], [1, 1], [3, 2], [2, 3], [8.5, 4], [4, 8.5], [94, 3], [3, 94], [0.5, 0.5], [49.3, 15.4], [12.5, 8.5], [0, 1], [1, 0], [33, 33], [60, 39]];
    const cases = [];
    for (const [two, next] of shares) cases.push([`tower ${two}/${next}`, K.ART.tower([['Everyone else', Math.max(0, 100 - two - next), 'g'], ['The next 8 wallets', next, 'o'], ['The 2 largest wallets', two, 'c']], 'JUP'), true]);
    for (const out of [0, 1, 3, 48, 97, 100]) cases.push([`supply ${out}`, K.ART.supply(out, 'JUP'), true]);
    for (const v of [[0.000029, 0.000185, 0.000203, 0.000341], [0.042, 0.19, 0.21, 0.34], [0.05, 0.21, 0.4, 0.9], [0.9, 0.4, 0.21, 0.05], [0.05, 0.9, 0.06, 0.9], [1, 1.01, 1.02, 1.03], [1.03, 1.02, 1.01, 1], [12.4, 0.5, 300, 9000], [0.0000012, 0.0000013, 0.0000011, 0.0000014]])
      cases.push([`cols ${v.join('/')}`, K.ART.cols([['Low case', v[0], 's'], ['Fair value', v[1], 'g'], ['Price', v[2], 'k'], ['High case', v[3], 's']]), true]);
    cases.push(['moves', K.ART.moves({ '24h': 13.6, '7d': -15, '30d': -13.2, '90d': -0.1 }), true]);
    for (const band of [1, 2, 3, 5, 10, 15, 18]) for (const said of ['within', 'ahead', 'behind']) cases.push([`band ${band} ${said}`, K.bandViz(band, 'HEAVYPULP', 'SOL', said), false]);
    for (const ws of [[[84, 10], [-64, 65], [-80, 25]], [[30, 20], [0, 45], [-35, 35]], [[2, 30], [1, 40], [0, 30]], [[-1, 30], [-2, 40], [-3, 30]], [[90, 33], [88, 33], [86, 34]]])
      for (const narrow of [false, true])
        cases.push([`fan ${ws.map((x) => x[0]).join('/')}${narrow ? ' narrow' : ''}`, K.fanViz(ws.map(([move, chance], i) => ({ name: ['bull', 'base', 'bear'][i], move, chance })), { band: 15, days: 90, bench: 'SOL', from: '6 Dec', to: '6 Mar', narrow }), false]);
    const series = (f) => Array.from({ length: 60 }, (_, i) => ({ t: Date.UTC(2026, 10, 7) + i * 864e5 / 2, v: f(i) }));
    for (const fl of [0.16, 0.2, 0.215, 0.27, 0.000183]) cases.push([`price floor ${fl}`, K.priceChart(series((i) => (fl < 0.01 ? 0.0002 : 0.21) * (1 + Math.sin(i / 6) * 0.2)), { sym: 'JUP', period: '30 days', floor: fl, label: (t) => new Date(t).toISOString().slice(5, 10) }), false]);
    const res = [];
    for (const [name, html, isIso] of cases) {
      const box = document.createElement('div');
      box.style.cssText = 'margin:8px;display:inline-block;border:1px dashed #ccc';
      box.innerHTML = html;
      host.append(box);
      const s = box.querySelector('svg');
      if (!s) continue;
      const vb = s.viewBox.baseVal, texts = [...s.querySelectorAll('text')].filter((t) => t.textContent.trim());
      // the lines of one label (a g.lab) are one block; any other word is a block of its own
      const blocks = [...s.querySelectorAll('g.lab')].map((g) => [...g.querySelectorAll('text')]).concat(texts.filter((x) => !x.closest('g.lab')).map((x) => [x]));
      const bb = blocks.map((ts) => {
        const bs = ts.map((x) => x.getBBox()), x0 = Math.min(...bs.map((q) => q.x)), y0 = Math.min(...bs.map((q) => q.y));
        return { t: ts.map((x) => x.textContent).join(' / '), b: { x: x0, y: y0, width: Math.max(...bs.map((q) => q.x + q.width)) - x0, height: Math.max(...bs.map((q) => q.y + q.height)) - y0 } };
      });
      for (let i = 0; i < bb.length; i++)
        for (let j = i + 1; j < bb.length; j++) {
          const A = bb[i].b, B = bb[j].b;
          if (A.x + 1 < B.x + B.width && B.x + 1 < A.x + A.width && A.y + 1 < B.y + B.height && B.y + 1 < A.y + A.height) res.push(`${name}: "${bb[i].t}" sits on "${bb[j].t}"`);
        }
      // a label never sits on a column that is not its own (the valuation picture marks its columns g.col)
      const cols = [...s.querySelectorAll('g.col')].map((g) => g.getBBox()), labs = [...s.querySelectorAll('g.lab')];
      labs.forEach((g, i) => {
        const A = [...g.querySelectorAll('text')].map((x) => x.getBBox()).reduce((a, q) => ({ x: Math.min(a.x, q.x), y: Math.min(a.y, q.y), r: Math.max(a.r, q.x + q.width), btm: Math.max(a.btm, q.y + q.height) }), { x: Infinity, y: Infinity, r: -Infinity, btm: -Infinity });
        cols.forEach((C, j) => { if (j !== i && cols.length === labs.length && A.x + 1 < C.x + C.width && C.x + 1 < A.r && A.y + 1 < C.y + C.height && C.y + 1 < A.btm) res.push(`${name}: label ${i + 1} sits on column ${j + 1}`); });
      });
      if (!isIso) for (const { t, b: A } of bb) if (A.x < vb.x - 0.5 || A.x + A.width > vb.x + vb.width + 0.5 || A.y < vb.y - 0.5 || A.y + A.height > vb.y + vb.height + 0.5) res.push(`${name}: "${t}" runs out of the picture`);
    }
    return { res, n: cases.length };
  });
  if (shots) await p.screenshot({ path: path.join(shots, `labels-${w}.png`), fullPage: true });
  console.log(out.res.length ? 'BAD ' : 'ok  ', `labels ${w}: ${out.n} pictures`);
  for (const r of out.res) console.log('     ' + r);
  bad += out.res.length;
  await p.close();
}
await b.close();
process.exit(bad ? 1 : 0);
