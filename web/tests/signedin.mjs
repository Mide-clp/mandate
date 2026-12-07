// Signed-in check: what a signed-in wallet sees. The app has no operator pages: /admin is the not-found page for every
// wallet, and no page names one. Run against the built app:
//   node tests/signedin.mjs            (MANDATE_URL, default http://127.0.0.1:8803)
// The session is a stand-in made here (a wallet whose session still says role "admin", then one that does not), so the
// check needs no wallet and signs nothing. It fails when "Running Mandate" shows anywhere, when /admin is anything but
// the not-found page, when the bar still offers "Sign in", or a page stops with an error or scrolls sideways.
import { createRequire } from 'node:module';
const require = createRequire(process.env.PLAYWRIGHT_FROM ?? import.meta.url);
const { chromium } = require('playwright');

const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:8803';
// a made-up address: no real wallet is named here
const WALLET = 'StandinWa11et' + 'ForTheSignedIn' + 'Check' + '1'.repeat(12);
const PAGES = ['/', '/check', '/activity', '/record', '/guide', '/more', '/admin'];

const b = await chromium.launch();
let bad = 0;
const say = (who, w, path, what) => { bad++; console.log(`${who} ${w}px ${path}: ${what}`); };
for (const role of [null, 'admin']) {
  const who = role ? 'admin' : 'member';
  for (const [w, h] of [[1440, 900], [390, 844]]) {
    const ctx = await b.newContext({ viewport: { width: w, height: h } });
    const p = await ctx.newPage();
    const errs = [];
    p.on('pageerror', (e) => errs.push(String(e)));
    await p.route((u) => u.pathname === '/api/me', (r) => r.fulfill({ json: { access: 'member', role, signed_in: true, subject: WALLET, team: null, teams: [] } }));
    await p.route((u) => u.pathname === '/api/list', (r) => r.fulfill({ json: { rows: [], limit: 25 } }));
    await p.route((u) => u.pathname === `/api/wallets/${WALLET}`, (r) => r.fulfill({ json: { state: 'empty', wallet: 'Stan…1111', sentence: 'Mandate found no coins in this wallet.', sub: '', read_at: '2026-12-06T12:00:00Z', checked_at: null, total_usd: 0, total_of: 0, count: 0, shown: 0, cap: 5, capped: false, owner: true, judged: [], listed: [], writing: 0, since: null, skipped: '', left_out: [], rules: null, counts: { total: 0, researched: 0 } } }));
    for (const path of PAGES) {
      errs.length = 0;
      await p.goto(base + path, { waitUntil: 'networkidle' });
      await p.waitForFunction(() => !document.querySelector('main [aria-busy="true"]'), null, { timeout: 20000 }).catch(() => {});
      await p.waitForTimeout(200);
      const text = await p.evaluate(() => document.body.innerText);
      const main = await p.evaluate(() => document.querySelector('main')?.innerText ?? '');
      const wide = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (errs.length) say(who, w, path, `page error: ${errs[0]}`);
      if (wide > 0) say(who, w, path, `scrolls sideways by ${wide}px`);
      if (await p.locator('header.top button', { hasText: /^Sign in$/ }).count()) say(who, w, path, 'the bar still offers "Sign in"');
      if (/Running Mandate/.test(text)) say(who, w, path, '"Running Mandate" shows');
      if (path === '/admin' && !/There is no page at this address|not found|No page/i.test(main)) say(who, w, path, '/admin is not the not-found page');
    }
    await ctx.close();
  }
}
await b.close();
console.log(bad ? `${bad} problems` : `${PAGES.length} pages, 2 sessions, 2 widths: no operator pages, no problems`);
process.exit(bad ? 1 : 0);
