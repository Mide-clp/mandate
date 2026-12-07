// Holdings check: a coin the wallet's answer carries is always drawn on the wallet page, whatever its state, on the
// public page (/wallet/{address}) and on the signed-in wallet's own page (/). Run against the built app:
//   node tests/holdings.mjs            (MANDATE_URL, default http://127.0.0.1:8803)
// The wallet's answer and the session are stand-ins made here, one per state, so the check needs no wallet and
// makes no lookup. It fails when a row is missing, when the page stops with an error, or when it scrolls sideways.
import { createRequire } from 'node:module';
const require = createRequire(process.env.PLAYWRIGHT_FROM ?? import.meta.url);
const { chromium } = require('playwright');

const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:8803';
// a made-up address: the answers are stand-ins, so no real wallet is named here
const WALLET = 'StandinWa11et' + 'ForTheHo1dings' + 'Check' + '1'.repeat(12);
const MINT = 'So11111111111111111111111111111111111111112';
const OTHER = 'JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN';

const row = (over = {}) => ({ rank: 1, mint: MINT, symbol: 'SOL', name: 'Solana', value_usd: 2.55, share: 1, judged: true, why_not: '', state: 'none', worst: '', tally: '', note: null, broken_condition_id: null, ...over });
const note = { call: { said_words: 'Likely to beat SOL' } };
const page = (over = {}) => ({
  state: 'nothing', wallet: 'Stan…1111', sentence: '', sub: '', read_at: '2026-12-05T14:29:24Z', checked_at: null, total_usd: 2.55, total_of: 1, count: 1, shown: 1, cap: 5,
  capped: false, owner: false, judged: [], listed: [], writing: 0, since: null, skipped: 'Mandate researches 1 of the 1 coin in this wallet.', left_out: [], rules: null,
  counts: { total: 1, researched: 1, stablecoin: 0, wrapped_sol: 0, delisted: 0, market: 0, value: 0, cap: 0 }, ...over,
});

// One case per state a row can be in. `want` is a word the row must carry beside the coin.
const CASES = [
  ['researched, no note yet (none)', page({ judged: [row({ state: 'none' })] }), 'Facts ready'],
  ['researched, note being written', page({ state: 'writing', writing: 1, judged: [row({ state: 'writing' })] }), 'Writing the note'],
  ['researched, next in line (queued)', page({ judged: [row({ state: 'none', note_state: 'queued' })] }), 'Next'],
  ["researched, the day's notes used (limit)", page({ state: 'limit', judged: [row({ state: 'limit' })] }), 'Facts ready'],
  ['researched, too few facts (thin)', page({ judged: [row({ state: 'thin' })] }), 'Facts ready'],
  ['researched, last try did not finish (stopped)', page({ judged: [row({ state: 'stopped' })] }), 'Facts ready'],
  ['researched, a state the page does not know', page({ judged: [row({ state: 'something_new' })] }), 'Facts ready'],
  ['researched, note ready and steady', page({ state: 'ready', judged: [row({ state: 'ready', note, worst: 'holds', tally: 'All 4 conditions hold' })] }), 'Steady'],
  ['researched, note ready, one condition outside', page({ state: 'ready', judged: [row({ state: 'ready', note, worst: 'out', tally: '1 of 4 outside its limit' })] }), 'Worth a look'],
  ['researched, note ready, a condition broken', page({ state: 'ready', judged: [row({ state: 'ready', note, worst: 'broken', tally: '1 of 4 broken' })] }), 'Needs you'],
  ['researched, note ready, could not check', page({ state: 'ready', judged: [row({ state: 'ready', note, worst: 'unknown', tally: '1 of 4 could not be checked' })] }), 'Could not check'],
  ['researched, note ready, daily review says needs you', page({ state: 'ready', judged: [row({ state: 'ready', note, worst: 'holds', review: { status: 'needs_you', line: 'The largest holder sold.' } })] }), 'Needs you'],
  ['shown and not researched only (listed), lists as the core sent them on 6 Dec', page({ judged: null, listed: [row({ judged: false, state: 'listed', why_not: 'SOL is listed, with no call' })], left_out: null }), 'Not researched'],
  ['one researched and one shown', page({ total_of: 2, judged: [row({ state: 'none' })], listed: [row({ rank: 2, mint: OTHER, symbol: 'JUP', name: 'Jupiter', judged: false, state: 'listed', why_not: 'A stablecoin is shown and not researched' })] }), 'Facts ready'],
  ['left out only (a wallet with one coin under $10)', page({ state: 'left_out', sentence: 'This wallet has 1 coin, and Mandate does not research it.', count: 0, shown: 0, left_out: [{ mint: MINT, symbol: 'SOL', name: 'Solana', value_usd: 2.72, share: 1, rule: 'value', detail: 'Worth under $10', anyway: false }], skipped: 'Mandate researches 0 of the 1 coin in this wallet. 1 is left out: 1 worth under $10.' }), 'Worth under $10'],
  ['left out only, answered as "empty" (an older answer): the coin still draws', page({ state: 'empty', count: 0, shown: 0, left_out: [{ mint: MINT, symbol: 'SOL', name: 'Solana', value_usd: 2.72, share: 1, rule: 'value', detail: 'Worth under $10', anyway: false }] }), 'Open SOL'],
  ['two rows with the same rank', page({ total_of: 2, judged: [row({ state: 'none' }), row({ mint: OTHER, symbol: 'JUP', name: 'Jupiter', state: 'writing' })] }), 'Facts ready'],
];

const b = await chromium.launch();
let bad = 0;
for (const signedIn of [false, true]) {
  for (const [w, h] of [[1440, 900], [390, 844]]) {
    const ctx = await b.newContext({ viewport: { width: w, height: h } });
    const p = await ctx.newPage();
    const errs = [];
    p.on('pageerror', (e) => errs.push(String(e)));
    let answer = null;
    await p.route((u) => u.pathname === `/api/wallets/${WALLET}`, (r) => r.fulfill({ json: answer }));
    await p.route((u) => u.pathname === '/api/list', (r) => r.fulfill({ json: { rows: [], limit: 25 } }));
    if (signedIn) await p.route((u) => u.pathname === '/api/me', (r) => r.fulfill({ json: { access: 'member', role: null, signed_in: true, subject: WALLET, team: null, teams: [] } }));
    for (const [name, body, want] of CASES) {
      errs.length = 0;
      answer = body;
      await p.goto(base + (signedIn ? '/' : `/wallet/${WALLET}`), { waitUntil: 'networkidle' });
      // the frame shows first; the rows are read once the page inside it has finished opening
      await p.waitForFunction(() => !document.querySelector('main [aria-busy="true"]'), null, { timeout: 20000 }).catch(() => {});
      await p.waitForTimeout(200);
      // a wallet with nothing researched or shown must draw its left-out coins without a click
      const leftOnly = !(body.judged ?? []).length && !(body.listed ?? []).length;
      const rows = leftOnly ? (body.left_out ?? []) : [...(body.judged ?? []), ...(body.listed ?? [])];
      const seen = await p.evaluate((sel) => [...document.querySelectorAll(sel)].map((e) => e.textContent ?? ''), leftOnly ? '.lorows > [role="row"]:not(.lohead)' : '.rows.hold > *');
      const missing = rows.filter((r) => !seen.some((t) => t.includes(r.symbol)));
      const wide = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      const problems = [
        errs.length && `page error: ${errs[0]}`,
        missing.length && `${missing.map((r) => r.symbol).join(', ')} not drawn on the page`,
        !missing.length && !seen.some((t) => t.includes(want)) && `no row says "${want}"`,
        seen.length !== rows.length && `${seen.length} rows drawn for ${rows.length} in the answer`,
        wide > 0 && `scrolls sideways by ${wide}px`,
      ].filter(Boolean);
      if (problems.length) { bad++; console.log(`${signedIn ? 'signed in' : 'public'} ${w}px, ${name}: ${problems.join('; ')}`); }
    }
    await ctx.close();
  }
}
await b.close();
console.log(bad ? `${bad} problems` : `${CASES.length} states, public and signed in, 2 widths: every coin drawn`);
process.exit(bad ? 1 : 0);
