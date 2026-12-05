// Opens every place at desk (1440) and phone (390) width, in the light and the night theme, against a running
// Mandate, and checks three things on each: no page error, no sideways scroll, and none of the words the interface
// never shows. Usage: PLAYWRIGHT_FROM=<dir with node_modules/playwright> MANDATE_URL=http://127.0.0.1:8803 node tests/pages.mjs [coin] [wallet]
import { createRequire } from 'node:module';
import path from 'node:path';
const require = createRequire(path.resolve(process.env.PLAYWRIGHT_FROM ?? '.') + '/');
const { chromium } = require('playwright');
const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:8803';
const [coin = 'JUP', wallet = ''] = process.argv.slice(2);
const PAGES = ['/', `/coin/${coin}`, `/coin/${coin}/research`, '/coin/NOSUCHCOINX', '/activity', '/record', '/check', '/guide', '/more', '/admin', '/nope'];
if (wallet) PAGES.push(`/wallet/${wallet}`);
// what a person never sees: how Mandate is run, built or paid for
const BAN = /\b(sample|demo|replay|recorded data|snapshot|judges?|hackathon|harness|budget|allowance|quota|rate limit|api key|billing|watch set|first grades|coming soon|not built|n\/a|undefined|NaN)\b/i;
const b = await chromium.launch();
let bad = 0;
for (const theme of ['day', 'night']) {
  for (const [w, h] of [[1440, 900], [390, 844]]) {
    const ctx = await b.newContext({ viewport: { width: w, height: h } });
    await ctx.addInitScript((t) => { try { localStorage.setItem('m-theme', t); } catch {} }, theme);
    const p = await ctx.newPage();
    const errs = [];
    p.on('pageerror', (e) => errs.push(String(e)));
    for (const u of PAGES) {
      errs.length = 0;
      await p.goto(base + u, { waitUntil: 'networkidle' });
      await p.waitForTimeout(250);
      const wide = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      const text = await p.evaluate(() => document.body.innerText);
      const hit = text.match(BAN);
      const blank = text.trim().length < 40;
      const problems = [errs.length && `page error: ${errs[0]}`, wide > 0 && `scrolls sideways by ${wide}px`, hit && `shows "${hit[0]}"`, blank && 'is blank'].filter(Boolean);
      if (problems.length) { bad++; console.log(`${theme} ${w}px ${u}: ${problems.join('; ')}`); }
    }
    await ctx.close();
  }
}
await b.close();
console.log(bad ? `${bad} problems` : `${PAGES.length} pages, 2 widths, 2 themes: no problems`);
process.exit(bad ? 1 : 0);
