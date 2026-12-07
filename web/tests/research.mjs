// Opens Research, a deep dive and a coin's page against a running Mandate with the research answers made up here,
// so the pages are checked with a finished deep dive whether or not the running Mandate has one. Checks on each:
// no page error, no sideways scroll, the words a reader must see, and none of the words a reader never sees.
// Usage: PLAYWRIGHT_FROM=<dir with node_modules/playwright> MANDATE_URL=http://127.0.0.1:8803 node tests/research.mjs [shots dir]
import { createRequire } from 'node:module';
import path from 'node:path';
const require = createRequire(path.resolve(process.env.PLAYWRIGHT_FROM ?? '.') + '/');
const { chromium } = require('playwright');
const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:8803';
const shots = process.argv[2];

const WALLET = 'Test' + '1'.repeat(40); // made up, and built from parts so it is not address-shaped in this file
const MINT = 'JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN';
const SID = '11111111-1111-4111-8111-111111111111', RID = '22222222-2222-4222-8222-222222222222', BID = '33333333-3333-4333-8333-333333333333';
const at = '2026-12-05T10:00:00Z', end = '2026-12-05T10:14:00Z';
const ev = (role, n, claim, url, reliability, supports = true, component = 'traction') => ({ id: n, role, claim_id: `${role}-${n}`, claim, source_url: url, reliability, supports, component, excerpt: '', retrieved_at: at });
const evidence = [
  ev('project', 1, 'Fees over 30 days were $11.8M, up from $9.7M', 'https://defillama.com/protocol/x', 'primary'),
  ev('project', 2, 'Volume doubled in November', 'https://x.com/someone/status/1', 'unknown'),
  ev('social', 3, 'Followers grew 2% in 30 days', 'https://x.com/x', 'primary'),
  ev('narrative', 4, 'The buyback is a proposal with no vote date', 'https://forum.example/t/1', 'primary', false),
  ev('onchain', 5, '54% of the supply is not out yet', 'https://www.coingecko.com/en/coins/x', 'primary', true, 'risk'),
  ev('onchain', 6, 'The top 10 wallets hold 21.4%', 'javascript:alert(1)', 'secondary')
];
const report = {
  report: { id: RID, subject_id: SID, bundle_id: BID, created_at: end, summary: 'Fees have grown while the price fell. Two unlocks stand in the way.', thesis: 'x', counter_thesis: 'y', confidence: 0.62, unknowns: ['Who buys the unlock'], risks: ['A quiet quarter cuts fees'],
    score_total: 71, score_components: { components: { traction: { points: 21, max: 25 }, onchain: { points: 16, max: 25 } } }, value_word: 'undervalued', value_gap_pct: -18, value_low_pct: -30, value_high_pct: -5 },
  evidence,
  call: { direction: 'undervalued', benchmark: 'BTC', horizon_days: 60, invalidation: '30-day fees fall below $9.0M.', what_market_misses: 'The fees it earns are not yet counted.',
    scenarios: [{ name: 'bear', probability: 0.25, assumption: 'The unlock is sold into thin pools.', implied_change_pct: -30 }, { name: 'bull', probability: 0.25, assumption: 'The buyback passes.', implied_change_pct: 35 }, { name: 'base', probability: 0.5, assumption: 'Fees hold.', implied_change_pct: 8 }],
    valuation: { fair_value_basis: 'Fees from swaps: $11.8M in 30 days.', market_implied: '9 times a year of fees.', gap: 'About 18% below.', margin_of_safety: 'A quiet quarter.', catalysts: ['The buyback vote'], comparables: ['Raydium', 'Orca'] } }
};
const run = (role, stage, n, summary) => ({ id: `run-${role}`, role, stage, status: 'done', started_at: at, finished_at: end, evidence_rows: n, summary });
const dive = {
  bundle: { id: BID, subject_id: SID, status: 'done', started_at: at, finished_at: end },
  runs: [run('project', 'research', 2, 'It is the main swap router on Solana.'), run('social', 'research', 1, 'Attention is steady.'), run('narrative', 'research', 1, null), run('onchain', 'research', 2, 'Supply is the weak point.'), run('contrarian', 'challenge', 0, null), run('synthesis', 'review', 0, null)],
  attacks: [{ target_claim_id: 'project-2', attack: 'One post with no figure behind it.', verdict: 'refuted', resolving_fact: null }, { target_claim_id: 'project-1', attack: 'Three months is not a trend.', verdict: 'weakened', resolving_fact: 'Fees for the first half of December.' }],
  report: { id: RID, score_total: 71, confidence: 0.62, direction: 'undervalued', horizon_days: 60, summary: report.report.summary, benchmark: 'BTC' }
};
const subject = { subject: { id: SID, identifier: MINT, name: 'Jupiter', status: 'watchlist' }, reports: [{ id: RID, created_at: end, confidence: 0.62, score_total: 71, summary: report.report.summary }], token: { symbol: 'JUP', solana_mint: MINT } };
const row = { id: SID, subject_id: SID, status: 'done', started_at: at, finished_at: end, report_id: RID };
const thesis = { state: 'active', versions: [], build: null, next_check_at: '2026-12-06T21:30:00Z', current: { id: 't', version: 1, status: 'active', stance: 'accumulate', horizon_months: 3, headline: 'Fees carry the price if the unlocks are absorbed.', created_at: end, superseded_at: null, last_checked_at: end,
  predicates: [{ predicate_id: 'p1', severity: 'fatal', claim: '30-day fees stay above $9.0M', state: 'holding', trip_count: 0, required: 2, last_value: '$11.8M', last_checked_at: end }, { predicate_id: 'p2', severity: 'watch', claim: 'Top 10 wallets hold less than 30%', state: 'tripping', trip_count: 1, required: 2, last_value: '31%', last_checked_at: end }] } };
const ANSWERS = [
  [/\/api\/research\/subjects\?wallet=/, [{ ...subject.subject, reports: 1, latest_report_id: RID, latest_score: 71, latest_rated_at: end }]],
  [/\/api\/research\/bundles\?/, [{ ...row, id: BID }]],
  [new RegExp(`/api/research/bundles/${BID}$`), dive],
  [new RegExp(`/api/research/reports/${RID}$`), report],
  [/\/api\/research\/subjects\/[^/]+\/thesis$/, thesis],
  [/\/api\/research\/subjects\/[^/]+\/asks$/, { quote: { enabled: true, ready: true }, asks: [] }],
  [/\/api\/research\/subjects\/[^/]+\/finding$/, { checks: { passed: true, at: end, holders: 612400, top10_pct: 21.4, rows: [{ name: 'a', label: 'Mint', state: 'pass', says: 'Nobody can make more coins', fails: '' }, { name: 'b', label: 'Supply', state: 'fail', says: '', fails: 'More than half the supply is not out yet' }, { name: 'c', label: 'Hidden', state: 'not_configured', says: 'x', fails: 'x' }] }, research: { running: false, bundle_at: end } }],
  [/\/api\/research\/subjects\/[^/]+$/, subject]
];
// what a reader never sees: how the work was done, what it cost, or the engine's own names for its parts
const BAN = /\b(data by coingecko|partner|in collaboration with|recommended by|session|sessions|queue|queued|tool call|budget|(?<!dollar-)cost|model|prompt|stage|sign-?off|run id|contrarian|synthesis|devil|second pass|in code|by ai|undefined|NaN|null)\b/i;
const PAGES = [
  ['research', '/research', ['Mandate is researching 1 of', 'Undervalued against Bitcoin', '71 of 100', 'Deep dives']],
  ['dive', `/research/deep-dive/${BID}`, ['Four researchers found 6 claims', '5 of them held up', 'The claim was taken out', 'What would settle it', 'defillama.com', 'Taken out']],
  ['coin', `/coin/${MINT}`, ['What would prove it wrong', 'On this page', 'The longer view', 'Each square is one claim', 'Where the price sits', 'Holders and safety', 'Who holds it', 'End of the shared research', 'Yours', 'Price data by CoinGecko', 'On-chain data provided by GeckoTerminal']]
];
// what one signed-in wallet has of its own on the coin, made up the same way
const mine = { mint: MINT, held: { value_usd: 1240.5, share: 0.18, read_at: end }, on_list: true, last_visit_at: null, changed: [],
  asks: [{ id: 'a1', state: 'done', question: 'What would break the case?', asked_at: end, fresh: false, answer: 'A fall in fees below $9.0M [S2, W1]. Volume holds (S9).', answer_sources: [{ ref: 'S4', source: 'Jupiter market figures', date: '2026-12-07', url: 'https://www.coingecko.com/en/coins/jupiter', web: false }], would_change: ['Fees for December'], sources: [{ claim: 'Fees over 30 days', source: 'defillama.com', date: '2026-12-05', url: 'https://defillama.com/protocol/x', ref: 'S2' }, { claim: 'Swap volume', source: 'Jupiter reaches a new record in swaps this week', date: '2026-12-06', url: 'https://example.org/n', ref: 'W1', web: true }], gaps: [] }, { id: 'a2', state: 'working', question: 'What changed this week?', asked_at: end, fresh: true, answer: null, would_change: [], sources: [], gaps: [] }],
  asks_today: 2, asks_limit: 5, anyway: null };
const b = await chromium.launch();
let bad = 0;
{
  const ctx = await b.newContext({ viewport: { width: 390, height: 844 } });
  await ctx.route('**/api/research/**', (route) => { const u = new URL(route.request().url()), hit = ANSWERS.find(([re]) => re.test(u.pathname + u.search)); return hit ? route.fulfill({ json: hit[1] }) : route.continue(); });
  await ctx.route('**/api/me', (route) => route.fulfill({ json: { signed_in: true, subject: WALLET, role: 'user', teams: [{ id: 1, name: 'Orchard' }], team: { id: 1, name: 'Orchard' }, access: 'member' } }));
  const VAULT = 'Vault' + '1'.repeat(39), SQUADS = 'Squad' + '1'.repeat(39);
  await ctx.route('**/api/t/1/treasury', (route) => route.fulfill({ json: { name: 'Orchard', multisig: SQUADS, vault: VAULT, threshold: 2, signers: 3, members: [], read_at: end, status: 'ok', warning: null } }));
  await ctx.route(new RegExp(VAULT), (route) => route.fulfill({ json: { state: 'ready', wallet: VAULT, read_at: end, total_usd: 100000, judged: [{ mint: MINT, symbol: 'JUP', value_usd: 31000, share: 0.31 }], listed: [], left_out: [] } }));
  await ctx.route('**/api/coin/*/mine', (route) => route.fulfill({ json: mine }));
  const p = await ctx.newPage();
  await p.goto(`${base}/coin/${MINT}`, { waitUntil: 'networkidle' });
  await p.waitForFunction(() => !document.body.innerText.includes('Opening Mandate'), null, { timeout: 20000 }).catch(() => {}); // the app's first screen
  await p.waitForSelector('#yours', { timeout: 20000 }).catch(() => {});
  await p.waitForTimeout(700);
  const text = await p.evaluate(() => document.querySelector('#yours')?.innerText ?? '');
  const must = ['Only you see this part', '$1,241 of JUP', '18.0% of your wallet', 'On your list', 'A fall in fees below $9.0M', 'Volume holds.', 'Mandate is working on your answer', 'defillama.com', "In your team's treasury", '$31,000 of JUP in Orchard', '31.0% of its treasury', "Open Orchard's treasury research"];
  const problems = [...must.filter((m) => !text.toLowerCase().includes(m.toLowerCase())).map((m) => `missing "${m}"`), ...(BAN.test(text) ? [`shows "${text.match(BAN)[0]}"`] : [])];
  if (/[[(]\s*[SW]\d+/.test(text)) problems.push('an answer shows a raw source ref');
  if ((await p.locator('a.cite').count()) !== 3) problems.push('answer source chips: ' + (await p.locator('a.cite').count()) + ' of 3');
  if (shots) await p.screenshot({ path: path.join(shots, 't-yours-390-day.png'), fullPage: true });
  console.log(problems.length ? 'BAD ' : 'ok  ', 'yours signed in 390 day', problems.join('; '));
  if (problems.length) console.log(text.slice(0, 600));
  bad += problems.length;
  await ctx.close();
}
{
  // a coin with a call and no deep dive: the one read is made up here, so the check does not lean on what the running Mandate holds
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } });
  await ctx.route('**/api/me', (route) => route.fulfill({ json: { signed_in: true, subject: WALLET, role: 'user', teams: [], team: null, access: 'member' } }));
  await ctx.route('**/api/status', (route) => route.fulfill({ json: { running: true, notes_open: true, research_open: true } }));
  await ctx.route('**/api/coin/*/mine', (route) => route.fulfill({ json: { mint: MINT, held: null, on_list: false, asks: [], asks_today: 0, asks_limit: 5, anyway: null, treasuries: [] } }));
  await ctx.route('**/api/coin/*/research', async (route) => {
    const r = await route.fetch(), j = await r.json();
    j.sections.research = { state: 'none', at: null, due_at: null, line: 'Mandate has not researched JUP in depth yet.' };
    j.sections.valuation = { state: 'none', at: null, due_at: null, line: 'Mandate values JUP once it has researched it in depth.' };
    j.sections.questions = { state: 'none', at: null, due_at: null, line: 'Questions open once Mandate has researched JUP.' };
    j.questions.open = false;
    j.research.ways = []; j.research.claims = []; j.research.risks = []; j.research.strength.score = null;
    j.valuation.fair_value_usd = null;
    return route.fulfill({ json: j });
  });
  await ctx.route('**/api/dives', (route) => route.fulfill({ json: { left: 2, of: 3 } }));
  await ctx.route('**/api/coin/*/dive', (route) => route.fulfill({ json: { state: 'queued', line: 'Mandate has started researching JUP in depth. It shows on this page when it is done.', left: 1, of: 3 } }));
  const before = { seen: false };
  const p = await ctx.newPage();
  const errs = [];
  p.on('pageerror', (e) => errs.push(String(e)));
  await p.goto(`${base}/coin/${MINT}`, { waitUntil: 'networkidle' });
  await p.waitForFunction(() => !document.body.innerText.includes('Opening Mandate'), null, { timeout: 20000 }).catch(() => {}); // the app's first screen
  await p.waitForSelector('#yours', { timeout: 20000 }).catch(() => {});
  await p.waitForTimeout(700);
  before.seen = (await p.evaluate(() => document.body.innerText)).includes('2 of 3 left today');
  await p.getByRole('button', { name: 'Research it now' }).click().catch(() => {});
  await p.waitForTimeout(500);
  const raw = await p.evaluate(() => document.body.innerText), text = raw.replace(/\s+/g, ' ');
  const must = ['Mandate has not researched JUP in depth yet.', 'Research it now in Yours', 'Three cases', 'Research JUP in depth', 'Mandate has started researching JUP in depth.', 'Questions open once Mandate has researched JUP.'];
  const problems = [...errs.map((e) => 'page error: ' + e.slice(0, 160)), ...must.filter((m) => !text.toLowerCase().includes(m.toLowerCase())).map((m) => `missing "${m}"`), ...(BAN.test(raw) ? [`shows "${raw.match(BAN)[0]}"`] : [])];
  if (!before.seen) problems.push('no "2 of 3 left today" beside the button');
  if (shots) await p.screenshot({ path: path.join(shots, 't-nodive-1440-day.png'), fullPage: true });
  console.log(problems.length ? 'BAD ' : 'ok  ', 'no deep dive, signed in 1440 day', problems.join('; '));
  bad += problems.length;
  await ctx.close();
}
// two more made-up reads: a longer view past its due time with every claim counting for the coin, and research closed
for (const [label, late, closed] of [['late, nothing against, 390 day', true, false], ['research closed, 1440 day', false, true]]) {
  const ctx = await b.newContext({ viewport: late ? { width: 390, height: 844 } : { width: 1440, height: 900 } });
  const shut = 'Mandate is not starting new research in depth right now. What is written stays as it is.';
  await ctx.route('**/api/me', (route) => route.fulfill({ json: { signed_in: true, subject: WALLET, role: 'user', teams: [], team: null, access: 'member' } }));
  await ctx.route('**/api/status', (route) => route.fulfill({ json: { running: true, notes_open: true, research_open: !closed, research_line: closed ? shut : null } }));
  await ctx.route('**/api/coin/*/mine', (route) => route.fulfill({ json: { mint: MINT, held: null, on_list: false, asks: [], asks_today: 0, asks_limit: 3, anyway: null, treasuries: [] } }));
  await ctx.route('**/api/coin/*/research', async (route) => {
    const r = await route.fetch(), j = await r.json();
    j.research.ways = [];
    if (late) {
      j.sections.research = { state: 'gathering', at: null, due_at: new Date(Date.now() - 3600e3).toISOString(), line: 'Mandate is researching JUP in depth. It is due within the hour.' };
      j.research.claims = (j.research.claims ?? []).map((c) => ({ ...c, counted: true, supports: true, effect: 'adds' }));
      if (!j.research.claims.length) j.research.claims = [{ id: 'c1', text: 'Swaps on Solana route through it.', topic: 'Use', counted: true, supports: true, effect: 'adds', source: { name: 'Jupiter', url: 'https://jup.ag' } }];
    } else {
      j.sections.research = { state: 'none', at: null, due_at: null, line: 'Mandate has not researched JUP in depth yet.' };
      j.research.claims = []; j.research.risks = []; j.research.strength.score = null;
    }
    return route.fulfill({ json: j });
  });
  const p = await ctx.newPage();
  const errs = [];
  p.on('pageerror', (e) => errs.push(String(e)));
  await p.goto(`${base}/coin/${MINT}`, { waitUntil: 'networkidle' });
  await p.waitForFunction(() => !document.body.innerText.includes('Opening Mandate'), null, { timeout: 20000 }).catch(() => {}); // the app's first screen
  await p.waitForSelector('#yours', { timeout: 20000 }).catch(() => {});
  await p.waitForTimeout(700);
  // the status read answers after the page has drawn; wait for the line it brings, or give up after 8 s
  await p.waitForFunction((t) => document.body.innerText.replace(/\s+/g, ' ').includes(t), late ? 'Taking longer than expected.' : shut, { timeout: 8000 }).catch(() => {});
  const raw = await p.evaluate(() => document.body.innerText), text = raw.replace(/\s+/g, ' ').toLowerCase();
  const must = late ? ['Taking longer than expected. This page fills in when it is written.', 'No claim counts against JUP.'] : [shut];
  const never = late ? ['It is due within the hour.'] : ['Research it now in Yours'];
  const askBtn = closed ? await p.getByRole('button', { name: /research it now/i }).count() : 0;
  const problems = [...errs.map((e) => 'page error: ' + e.slice(0, 160)), ...must.filter((m) => !text.includes(m.toLowerCase())).map((m) => `missing "${m}"`), ...never.filter((m) => text.includes(m.toLowerCase())).map((m) => `still shows "${m}"`), ...(askBtn ? ['an ask button shows while research is closed'] : []), ...(BAN.test(raw) ? [`shows "${raw.match(BAN)[0]}"`] : [])];
  if (shots) await p.screenshot({ path: path.join(shots, `t-${late ? 'late' : 'closed'}.png`), fullPage: true });
  console.log(problems.length ? 'BAD ' : 'ok  ', label, problems.join('; '));
  bad += problems.length;
  await ctx.close();
}
// the longer view after its checks have run: one condition holds, one is close, one is broken
for (const [w, h] of [[1440, 900], [390, 844]]) {
  const ctx = await b.newContext({ viewport: { width: w, height: h } });
  await ctx.route('**/api/coin/*/research', async (route) => {
    const r = await route.fetch(), j = await r.json(), at = new Date(Date.now() - 2 * 3600e3).toISOString();
    const base = (j.research.view?.conditions?.length ? j.research.view.conditions : j.thesis?.conditions ?? []).slice(0, 3);
    while (base.length < 3) base.push({ id: 'k' + base.length, text: 'Swaps through it stay above $100 million a day.', measure: 'Swap volume', limit: '$100 million', now: '$140 million', line: '', readings: [] });
    const st = ['holds', 'broken', 'broken'], early = new Date(Date.now() - 50 * 3600e3).toISOString();
    // one back inside since an earlier break, one broken since an earlier check, one broken at the latest check on one reading
    const br = [early, early, at];
    j.research.view = { ...(j.research.view ?? {}), conditions: base.map((c, i) => ({ ...c, status: st[i], checked_at: at, broken_at: br[i], back_at: i === 0 && w === 390 ? at : null, streak: i === 2 ? 1 : c.streak ?? null, needed: i === 2 ? 1 : c.needed ?? 3 })), conditions_state: 'broken' };
    return route.fulfill({ json: j });
  });
  const p = await ctx.newPage();
  const errs = [];
  p.on('pageerror', (e) => errs.push(String(e)));
  await p.goto(`${base}/coin/${MINT}`, { waitUntil: 'networkidle' });
  await p.waitForFunction(() => !document.body.innerText.includes('Opening Mandate'), null, { timeout: 20000 }).catch(() => {}); // the app's first screen
  await p.waitForSelector('#conditions', { timeout: 20000 }).catch(() => {});
  await p.waitForTimeout(700);
  const raw = await p.evaluate(() => document.body.innerText), text = raw.replace(/\s+/g, ' ');
  const cond = await p.evaluate(() => document.querySelector('#conditions')?.innerText ?? '');
  const must = ['Holds, checked', 'Broken', w === 390 ? 'Back inside its limit since ' : 'Back inside its limit at the check on ', '. Still broken at the check on ', ', after 1 check outside its limit.'];
  if (/Broken[^]{0,120}It breaks after/.test(cond) || /Checked [^.]*UTC\. Broke/.test(cond)) must.push('a broken condition still printing its check line');
  const problems = [...errs.map((e) => 'page error: ' + e.slice(0, 160)), ...must.filter((m) => !text.includes(m)).map((m) => `missing "${m}"`), ...(/ is broken\.| are broken\./.test(text) ? [] : ['no broken count']), ...(BAN.test(raw) ? [`shows "${raw.match(BAN)[0]}"`] : [])];
  const wide = await p.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1);
  if (wide) problems.push('scrolls sideways');
  if (shots) await p.locator('#conditions').screenshot({ path: path.join(shots, `t-states-${w}.png`) }).catch(() => {});
  console.log(problems.length ? 'BAD ' : 'ok  ', `longer view broken three ways ${w} day`, problems.join('; '));
  bad += problems.length;
  await ctx.close();
}
// a condition the check could not settle has its own state, the engine's line, and is not counted as holding
{
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } });
  const said = 'Mandate could not tell from the news on 7 Dec whether this still holds.';
  await ctx.route('**/api/coin/*/research', async (route) => {
    const r = await route.fetch(), j = await r.json(), at2 = new Date(Date.now() - 2 * 3600e3).toISOString();
    for (const c of j.thesis?.conditions ?? []) (c.status = 'holds'), (c.checked_at = at2);
    j.thesis.state = 'holds';
    j.research.view = { ...(j.research.view ?? {}), conditions: [{ id: 'news1', text: 'Solana DEX aggregator volume share remains above 50%', kind: 'news', weight: 'must_hold', status: 'unknown', checked_at: at2, broken_at: null, back_at: null, now_display: '', line: said, readings: [], why: '' }, { id: 'n2', text: 'Market value stays above $100.0 million', kind: 'number', weight: 'structural', status: 'unknown', checked_at: null, broken_at: null, back_at: null, now_display: '', line: 'Not checked yet.', readings: [], why: 'Value.market_cap is currently $172.6 million. Flow.volume_vs_20d stands at 1.0484 multiple on 675588 dollars of pools.' }], conditions_state: 'unchecked', next_check_at: new Date(Date.now() + 3 * 3600e3).toISOString() };
    j.conditions = { ...(j.conditions ?? {}), state: 'holds' };
    return route.fulfill({ json: j });
  });
  const p = await ctx.newPage();
  const errs = [];
  p.on('pageerror', (e) => errs.push(String(e)));
  await p.goto(`${base}/coin/${MINT}`, { waitUntil: 'networkidle' });
  await p.waitForFunction(() => !document.body.innerText.includes('Opening Mandate'), null, { timeout: 20000 }).catch(() => {});
  await p.waitForSelector('#conditions', { timeout: 20000 }).catch(() => {});
  await p.waitForTimeout(700);
  const text = (await p.evaluate(() => document.body.innerText)).replace(/\s+/g, ' ');
  const problems = [...errs.map((e) => 'page error: ' + e.slice(0, 160))];
  for (const m of ['Could not tell', said, 'First check', 'Checked every night from', 'The market value is currently $172.6 million.', 'Trading volume against its 20-day average stands at 1.05 times on about $680,000 of pools.']) if (!text.includes(m)) problems.push(`missing "${m}"`);
  for (const m of ['Not checked yet.', 'Value.market_cap', 'Flow.volume', '1.0484', '675588']) if (text.includes(m)) problems.push(`shows "${m}"`);
  if (!/\d+ of \d+ conditions hold\. Mandate could not tell for one at the last check\./.test(text)) problems.push('the head counts a condition it could not judge as holding');
  if (/All \d+ conditions hold\./.test(text)) problems.push('says all conditions hold');
  if (shots) await p.locator('#conditions').screenshot({ path: path.join(shots, 't-unknown.png') }).catch(() => {});
  console.log(problems.length ? 'BAD ' : 'ok  ', 'longer view could not tell 1440 day', problems.join('; '));
  bad += problems.length;
  await ctx.close();
}
// a coin held by the wallet in view carries a breadcrumb back to that wallet; one it does not hold carries none
for (const [coin, w, want] of [[MINT, 1440, 'Wallet '], [MINT, 390, '← Wallet '], ['BONK', 1440, '']]) {
  const ctx = await b.newContext({ viewport: { width: w, height: 900 } });
  await ctx.addInitScript((a) => { try { sessionStorage.setItem('m-view', a); } catch {} }, WALLET);
  await ctx.route(new RegExp('/api/wallets/' + WALLET), (route) => route.fulfill({ json: { state: 'ready', wallet: WALLET, read_at: end, total_usd: 5000, judged: [{ mint: MINT, symbol: 'JUP', value_usd: 1200, share: 0.24 }], listed: [], left_out: [] } }));
  const p = await ctx.newPage();
  const errs = [];
  p.on('pageerror', (e) => errs.push(String(e)));
  await p.goto(`${base}/coin/${coin}`, { waitUntil: 'networkidle' });
  await p.waitForFunction(() => !document.body.innerText.includes('Opening Mandate'), null, { timeout: 20000 }).catch(() => {});
  if (want) await p.waitForSelector('nav.crumb', { timeout: 8000 }).catch(() => {});
  else await p.waitForTimeout(2000);
  const crumb = (await p.locator('nav.crumb').count()) ? (await p.locator('nav.crumb').innerText()).replace(/\s+/g, ' ').trim() : '';
  const problems = [...errs.map((e) => 'page error: ' + e.slice(0, 160))];
  if (want && !crumb.startsWith(want)) problems.push(`breadcrumb reads "${crumb}"`);
  if (want && w === 1440 && !crumb.endsWith('› JUP')) problems.push(`breadcrumb does not end with the coin: "${crumb}"`);
  if (!want && crumb) problems.push(`a coin the wallet does not hold has a breadcrumb: "${crumb}"`);
  console.log(problems.length ? 'BAD ' : 'ok  ', `breadcrumb ${coin === MINT ? 'JUP' : coin} ${w}`, problems.join('; '));
  bad += problems.length;
  await ctx.close();
}
// privacy on Research: a wallet's own questions show only to that wallet signed in; anyone else viewing the wallet,
// signed in or out, sees the shared research and never asks for questions at all. The asks answer below holds a
// question on purpose, as if the door had let one through, so the page itself is tested.
const OTHER = 'Othr' + '2'.repeat(40);
// the read below also sends a coin this browser never opened, as if the server had let one through: the page must drop it
const RECENT = { coins: [{ mint: MINT, symbol: 'JUP', name: 'Jupiter', researched_at: end }, { mint: 'Bonk' + '3'.repeat(40), symbol: 'NOTMINE', name: 'Not brought', researched_at: end }] };
for (const [label, signedAs, inView, recent, fresh] of [['privacy: own wallet, signed in', WALLET, WALLET, null], ['privacy: another wallet, signed in', OTHER, WALLET, null], ['privacy: a wallet, signed out', null, WALLET, null], ['no wallet: recently researched', null, null, RECENT], ['no wallet: nothing opened, nothing listed', null, null, RECENT, true], ['no wallet: nothing to list', null, null, 404]]) {
  const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } });
  if (inView) await ctx.addInitScript((a) => { try { sessionStorage.setItem('m-view', a); } catch {} }, inView);
  // this browser opened JUP before (and only JUP), unless the visitor is new
  if (!fresh) await ctx.addInitScript((m) => { try { localStorage.setItem('mandate.opened', JSON.stringify([{ mint: m, symbol: 'JUP', name: 'Jupiter', at: '2026-12-05T10:00:00Z' }])); } catch {} }, MINT);
  if (signedAs) await ctx.route('**/api/me', (route) => route.fulfill({ json: { signed_in: true, subject: signedAs, role: 'user', teams: [], team: null, access: 'member' } }));
  let askReads = 0;
  await ctx.route('**/api/research/**', (route) => {
    const u = new URL(route.request().url()), k = u.pathname + u.search;
    if (/\/api\/research\/recent/.test(k)) return recent === 404 ? route.fulfill({ status: 404, json: { error: 'not_found' } }) : route.fulfill({ json: recent ?? { coins: [] } });
    if (/\/subjects\/[^/]+\/asks$/.test(k)) return (askReads++, route.fulfill({ json: { quote: { enabled: true, ready: true }, asks: [{ id: 'q9', question: 'Is the unlock priced in?', fresh: false, status: 'done', created_at: end, finished_at: end, answer: { answer: 'Partly.' } }] } }));
    const hit = ANSWERS.find(([re]) => re.test(k));
    return hit ? route.fulfill({ json: hit[1] }) : route.continue();
  });
  const p = await ctx.newPage();
  const errs = [];
  p.on('pageerror', (e) => errs.push(String(e)));
  await p.goto(`${base}/research`, { waitUntil: 'networkidle' });
  await p.waitForFunction(() => !document.body.innerText.includes('Opening Mandate'), null, { timeout: 20000 }).catch(() => {});
  await p.waitForTimeout(1500);
  const text = (await p.evaluate(() => document.querySelector('main')?.innerText ?? '')).replace(/\s+/g, ' ');
  const own = signedAs && signedAs === inView;
  const must = !inView ? (recent === RECENT && !fresh ? ['Recently researched', 'JUP', 'Researched 5 Dec'] : ['Research is done on the coins you bring.']) : own ? ['Research for Your wallet', 'Your questions and answers', 'Is the unlock priced in?'] : ['Research for Wallet', 'Mandate is researching 1 of'];
  const never = own ? [] : ['Is the unlock priced in?', 'Your questions', 'Questions and answers'];
  if (!inView && (recent !== RECENT || fresh)) never.push('Recently researched');
  if (!inView) never.push('pick', 'buy', 'top coins', 'NOTMINE', 'Not brought');
  const problems = [...errs.map((e) => 'page error: ' + e.slice(0, 160)), ...must.filter((m) => !text.toLowerCase().includes(m.toLowerCase())).map((m) => `missing "${m}"`), ...never.filter((m) => text.toLowerCase().includes(m.toLowerCase())).map((m) => `shows "${m}"`)];
  if (!own && askReads) problems.push(`read questions ${askReads} times for a wallet that is not the reader's`);
  if (BAN.test(text)) problems.push(`shows "${text.match(BAN)[0]}"`);
  if (shots) await p.screenshot({ path: path.join(shots, `t-${label.replace(/[^a-z]+/gi, '-')}.png`), fullPage: true });
  console.log(problems.length ? 'BAD ' : 'ok  ', label, problems.join('; '));
  if (problems.length) console.log('     the page said:', text.slice(0, 240));
  bad += problems.length;
  await ctx.close();
}
for (const theme of ['day', 'night']) {
  for (const [w, h] of [[1440, 900], [390, 844]]) {
    const ctx = await b.newContext({ viewport: { width: w, height: h } });
    await ctx.addInitScript(([t, a]) => { try { localStorage.setItem('m-theme', t); sessionStorage.setItem('m-view', a); } catch {} }, [theme, WALLET]);
    await ctx.route('**/api/research/**', (route) => {
      const u = new URL(route.request().url()), k = u.pathname + u.search;
      const hit = ANSWERS.find(([re]) => re.test(k));
      return hit ? route.fulfill({ json: hit[1] }) : route.continue();
    });
    const p = await ctx.newPage();
    const errs = [];
    p.on('pageerror', (e) => errs.push(String(e)));
    for (const [name, u, must] of PAGES) {
      errs.length = 0;
      await p.goto(base + u, { waitUntil: 'networkidle' });
      await p.waitForFunction(() => !document.body.innerText.includes('Opening Mandate'), null, { timeout: 20000 }).catch(() => {}); // the app's first screen
      await p.waitForSelector('.mast[aria-busy="true"]', { state: 'detached', timeout: 20000 }).catch(() => {}); // a busy Mandate asks the page to wait
      await p.waitForTimeout(700);
      const text = await p.evaluate(() => document.querySelector('main')?.innerText ?? '');
      const over = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      const jsLinks = await p.evaluate(() => [...document.querySelectorAll('a[href]')].filter((a) => /^javascript:/i.test(a.getAttribute('href'))).length);
      const problems = [...errs.map((e) => 'page error: ' + e.slice(0, 160)), ...(over > 1 ? [`scrolls sideways by ${over}`] : []), ...must.filter((m) => !text.replace(/\s+/g, ' ').toLowerCase().includes(m.toLowerCase())).map((m) => `missing "${m}"`), ...(BAN.test(text) ? [`shows "${text.match(BAN)[0]}"`] : []), ...(jsLinks ? ['links a source that is not a web address'] : [])];
      if (shots) await p.screenshot({ path: path.join(shots, `t-${name}-${w}-${theme}.png`), fullPage: true });
      console.log(problems.length ? 'BAD ' : 'ok  ', `${name} ${w} ${theme}`, problems.join('; '));
      if (problems.length) console.log('     the page said:', text.slice(0, 200).replace(/\n+/g, ' | '));
      bad += problems.length;
    }
    await ctx.close();
  }
}
await b.close();
process.exit(bad ? 1 : 0);
