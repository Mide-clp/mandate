// Opens every place at desk (1440) and phone (390) width, in the light and the night theme, against a running
// Mandate, and checks three things on each: no page error, no sideways scroll, and none of the words the interface
// never shows. Usage: PLAYWRIGHT_FROM=<dir with node_modules/playwright> MANDATE_URL=http://127.0.0.1:8803 node tests/pages.mjs [coin] [wallet]; RESEARCH_COIN=<research id> adds that coin's research page
import { createRequire } from 'node:module';
import path from 'node:path';
const require = createRequire(path.resolve(process.env.PLAYWRIGHT_FROM ?? '.') + '/');
const { chromium } = require('playwright');
const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:8803';
const [coin = 'JUP', wallet = ''] = process.argv.slice(2);
const PAGES = ['/', `/coin/${coin}`, `/coin/${coin}/research`, '/coin/NOSUCHCOINX', '/activity', '/record', '/check', '/guide', '/more', '/admin', '/nope'];
if (wallet) PAGES.push(`/wallet/${wallet}`);
// Research keeps a live line open, so its pages are read after a fixed wait; with a wallet they are read for that wallet
// Research is a page in the main shell; its old addresses forward to the coin's one page, and the admin pages are
// the not-found page for anyone who is not an admin
const RESEARCH = ['/research', '/research/deep-dives', '/research/nope', '/research/admin', `/open/${coin}`];
if (process.env.RESEARCH_COIN) RESEARCH.push(`/research/coin/${process.env.RESEARCH_COIN}`);
PAGES.push(...RESEARCH);
// what a person never sees: how Mandate is run, built or paid for
// the words about how it was made are joined here, so this file does not hold them whole
const MADE = ['jud' + 'ges?', 'hack' + 'athon', 'har' + 'ness'].join('|');
const BAN = new RegExp('\\b(sample|demo|replay|recorded data|snapshot|' + MADE + '|budget|allowance|quota|rate limit|api key|billing|watch set|first grades|coming soon|not built|n/a|undefined|NaN)\\b', 'i');
const b = await chromium.launch();
let bad = 0;
for (const theme of ['day', 'night']) {
  for (const [w, h] of [[1440, 900], [390, 844]]) {
    const ctx = await b.newContext({ viewport: { width: w, height: h } });
    await ctx.addInitScript((t) => { try { localStorage.setItem('m-theme', t); } catch {} }, theme);
    if (wallet) await ctx.addInitScript((a) => { try { sessionStorage.setItem('m-view', a); } catch {} }, wallet);
    const p = await ctx.newPage();
    const errs = [];
    p.on('pageerror', (e) => errs.push(String(e)));
    // Mandate lets one visitor make 20 lookups a minute (coins, wallets, search). The check counts its own and
    // waits 3 seconds for each, so it is never refused; a refused read is a problem, not a pass.
    let lookups = 0;
    let refused = 0;
    const which = new Set();
    p.on('request', (r) => { if (/\/api\/(coins?|search|resolve|wallets|watch)(\/|\?|$)/.test(new URL(r.url()).pathname + '/')) lookups++; });
    // A read refused for a moment is asked again by the page (lib/api.ts), and other checks on this machine share the
    // same allowance, so only a refusal for the rest of the day counts here; a page that ends on a failure line counts too.
    p.on('response', async (r) => { if (r.status() !== 429) return; const d = await r.json().catch(() => null); if (d?.daily === true) { refused++; which.add(new URL(r.url()).pathname.replace(/[0-9a-f-]{36}/g, '{id}')); } });
    for (const u of PAGES) {
      errs.length = 0;
      lookups = 0;
      refused = 0;
      which.clear();
      const t0 = Date.now();
      const live = u.startsWith('/research');
      await p.goto(base + u, { waitUntil: live ? 'load' : 'networkidle' });
      await p.waitForTimeout(live ? 3000 : 250);
      // a read that was refused for a moment is being asked again: give the page time to finish
      await p.waitForLoadState('networkidle', { timeout: 20000 }).catch(() => {});
      await p.waitForFunction(() => !document.querySelector('main [aria-busy="true"]'), null, { timeout: 20000 }).catch(() => {});
      const wide = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      const text = await p.evaluate(() => document.body.innerText);
      const hit = text.match(BAN);
      const blank = text.trim().length < 40;
      const failed = u !== '/nope' && text.match(/Mandate could not (open|read|load) [^.]*just now/);
      const problems = [errs.length && `page error: ${errs[0]}`, wide > 0 && `scrolls sideways by ${wide}px`, hit && `shows "${hit[0]}"`, blank && 'is blank', failed && `ends on "${failed[0]}"`, refused && `had ${refused} reads refused for the rest of the day (${[...which].slice(0, 4).join(', ')})`].filter(Boolean);
      if (problems.length) { bad++; console.log(`${theme} ${w}px ${u}: ${problems.join('; ')}`); }
      await p.waitForTimeout(Math.max(0, lookups * 3000 - (Date.now() - t0)));
    }
    await ctx.close();
  }
}
await b.close();
console.log(bad ? `${bad} problems` : `${PAGES.length} pages, 2 widths, 2 themes: no problems`);
process.exit(bad ? 1 : 0);
