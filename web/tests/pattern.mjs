// Your pattern and its prepared sale, as a signed-in wallet sees them. The answers are stand-ins.
// Thus the check needs no wallet and signs nothing:
//   node tests/pattern.mjs            (MANDATE_URL, default http://127.0.0.1:8803; SHOTS=dir to keep screenshots)
// It fails when the wallet page has no "Your pattern".
// It fails when the sale sheet lacks the amount, the price impact, the minimum or its two buttons.
// It fails when a coin's Yours block has no sale, or a signed-out visitor sees a pattern.
// It fails when a page stops with an error or scrolls sideways.
import { createRequire } from 'node:module';
const require = createRequire(process.env.PLAYWRIGHT_FROM ?? import.meta.url);
const { chromium } = require('playwright');

const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:8803';
const shots = process.env.SHOTS ?? '';
// made-up addresses: no real wallet or coin is named here
const WALLET = 'StandinWa11et' + 'ForThePattern' + 'Check' + '1'.repeat(13);
const MINT = 'StandinCoin' + 'ForThePattern' + 'Check' + '2'.repeat(15);
const hit = { mint: MINT, symbol: 'MYRO', share: 0.5, reason: 'gain', heading: 'Sell 50% of MYRO now: your +50% pattern', line: 'MYRO is 62% above what you paid.', entry_usd: 0.0000636, price_usd: 0.000103, since: '2026-12-01T09:00:00Z' };
const pattern = {
  state: 'ready', sentence: 'Selling half at +50% and the rest at -20% would have made you 2.66 SOL more over 21 trades (likely).',
  sub: "From your buys between 25 Nov and 6 Dec, against what you actually sold them for. Coins you still hold are counted at today's price.",
  words: 'selling half at +50% and the rest at -20%', more_sol: 2.66, trades: 21, beat: 14, sure: 'likely', sure_line: 'It beat what you did in 14 of 21 trades.',
  from: '2026-11-25T10:03:37Z', to: '2026-12-06T18:02:36Z', found_at: '2026-12-07T20:00:00Z', wallet: 'Stan…1111',
  others: [{ key: 'gain50', words: 'selling at +50%', more_sol: 1.2, say: '1.20 SOL more', beat: 12 }, { key: 'time24', words: 'selling 24 hours after you buy', more_sol: -3.1, say: '3.10 SOL less', beat: 6 }],
  hits: [hit]
};
const src = { from: 'Jupiter', at: '2026-12-07T20:11:46Z', detail: '' };
const fresh = () => ({ ...sale, prepared_at: new Date().toISOString(), expires_at: new Date(Date.now() + 60000).toISOString() });
// The coin page's answer is JUP's, read one time (COIN_FROM, default MANDATE_URL), with the stand-in coin's address.
const JUP = 'JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN';
const coin = await fetch(`${process.env.COIN_FROM ?? base}/api/coin/${JUP}`).then((r) => r.text()).then((t) => JSON.parse(t.replaceAll(JUP, MINT).replaceAll('"JUP"', '"MYRO"')));
const sale = {
  state: 'ready', sentence: hit.heading, line: hit.line, read_only: false, mint: MINT, symbol: 'MYRO', wallet: 'Stan…1111',
  sells: { raw: '50000500000000', value: 50000.5, display: '50,000.5 MYRO', source: src }, all: false, held_display: '100,001 MYRO',
  usd: { value: 5.16, display: 'about $5.16', source: src }, expected: { value: 5.15, display: '5.15 USDC', source: src }, least: { value: 5.13, display: '5.13 USDC', source: src },
  drop: { pct: 0.017, display: 'Drops the price under 0.1%', max_pct: 1, pool_line: '$MYRO / USDC, $126,562 in the pool', jupiter_pct: 0.017 },
  pools: { count: 1, display: '1 pool, found by Jupiter', labels: ['Raydium'] }, fee: { lamports: 11488, display: 'About 0.000011 SOL' },
  why: 'Your pattern sells 50% of what you hold. Selling it drops the price under 0.1%. Mandate never prepares a sale that drops the price more than 1%.',
  prepared_at: new Date().toISOString(), expires_at: new Date(Date.now() + 60000).toISOString(), transaction: 'AQAB'
};
const holdings = { state: 'ready', wallet: 'Stan…1111', sentence: '', sub: '', read_at: '2026-12-07T12:00:00Z', checked_at: null, total_usd: 10.3, total_of: 1, count: 1, shown: 1, cap: 5, capped: false, owner: true,
  judged: [], listed: [{ mint: MINT, symbol: 'MYRO', name: 'Myro', value_usd: 10.3, share: 1, why_not: 'Mandate has no note on it yet.' }], writing: 0, since: null, skipped: '', left_out: [], rules: null, counts: { total: 1, researched: 0 } };

const b = await chromium.launch();
let bad = 0;
const say = (w, where, what) => { bad++; console.log(`${w}px ${where}: ${what}`); };
for (const signed of [true, false]) {
  for (const [w, h] of [[1440, 900], [390, 844]]) {
    const ctx = await b.newContext({ viewport: { width: w, height: h } });
    const p = await ctx.newPage();
    const errs = [];
    p.on('pageerror', (e) => errs.push(String(e)));
    await p.route((u) => u.pathname === '/api/me', (r) => r.fulfill({ json: signed ? { access: 'member', role: null, signed_in: true, subject: WALLET, team: null, teams: [] } : { signed_in: false } }));
    await p.route((u) => u.pathname === '/api/list', (r) => r.fulfill({ json: { rows: [], limit: 25 } }));
    await p.route((u) => u.pathname === `/api/wallets/${WALLET}`, (r) => r.fulfill({ json: holdings }));
    await p.route((u) => u.pathname === '/api/sales/pattern', (r) =>
      r.request().method() === 'POST' ? r.fulfill({ json: fresh() }) : r.fulfill({ json: signed ? pattern : { state: 'sign_in', sentence: 'Sign in with your wallet to see your pattern.', hits: [], trades: 0, wallet: '' } }));
    await p.route((u) => u.pathname === `/api/coin/${MINT}`, (r) => r.fulfill({ json: coin }));
    await p.route((u) => u.pathname === `/api/coin/${MINT}/mine`, (r) => r.fulfill({ json: { mint: MINT, held: { amount: 100001, value_usd: 10.3, share: 1, read_at: '2026-12-07T12:00:00Z' }, on_list: false, treasuries: [], asks: [], asks_today: 0, asks_limit: 5, anyway: null } }));
    const tag = `${signed ? 'in' : 'out'} ${w}`;
    // the wallet's own page
    await p.goto(base + '/', { waitUntil: 'networkidle' });
    await p.waitForTimeout(400);
    const has = await p.locator('#pattern').count();
    if (signed && !has) say(tag, '/', 'no "Your pattern" section');
    if (!signed && has) say(tag, '/', 'a signed-out visitor sees a pattern');
    if (signed && has) {
      const t = await p.locator('#pattern').innerText();
      if (!t.includes('2.66 SOL more over 21 trades (likely)')) say(tag, '/', 'the pattern sentence is missing');
      if (!t.includes('Sell 50% of MYRO now: your +50% pattern')) say(tag, '/', 'the hit is missing');
      if (shots) await p.screenshot({ path: `${shots}/pattern-${w}.png`, fullPage: true });
      await p.getByRole('button', { name: 'Prepare the sale' }).first().click();
      await p.waitForSelector('[role="dialog"]');
      await p.waitForTimeout(300);
      const d = await p.locator('[role="dialog"]').innerText();
      for (const want of ['50,000.5 MYRO', '5.13 USDC', 'Drops the price under 0.1%', '$MYRO / USDC, $126,562 in the pool', 'Sign in your wallet', 'Not now']) if (!d.includes(want)) say(tag, 'sale sheet', `missing "${want}"`);
      if (shots) await p.screenshot({ path: `${shots}/sale-${w}.png` });
      await p.getByRole('button', { name: 'Not now' }).click();
    }
    // the coin's Yours block
    await p.goto(base + `/coin/${MINT}`, { waitUntil: 'networkidle' });
    await p.waitForTimeout(600);
    const y = await p.locator('#yours').innerText().catch(() => '');
    if (signed && !y.includes('Sell 50% of MYRO now')) say(tag, '/coin', 'Yours has no sale that follows the pattern');
    if (!signed && /your pattern/i.test(y)) say(tag, '/coin', 'a signed-out visitor sees a pattern');
    if (signed && shots) await p.locator('#yours').screenshot({ path: `${shots}/yours-${w}.png` }).catch(() => {});
    const wide = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    if (wide > 0) say(tag, '/coin', `scrolls sideways by ${wide}px`);
    if (errs.length) say(tag, 'pages', `page error: ${errs[0]}`);
    await ctx.close();
  }
}
await b.close();
console.log(bad ? `${bad} problems` : 'Your pattern, its sale sheet and the coin page: signed in and out, 2 widths, no problems');
process.exit(bad ? 1 : 0);
