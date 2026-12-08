// One Squads, all seven places, at 1440 and 390 wide, for four visitors.
// The visitors: signed out; signed in but not a member; a member of a Squads that nobody keeps; a member of a kept team.
// The kept team has one suggested change, which the check opens and dismisses.
// Every answer about the Squads is a stand-in with made-up addresses. The check reads nothing from Solana and starts no check-up:
//   PLAYWRIGHT_FROM=<dir with node_modules/playwright> MANDATE_URL=http://127.0.0.1:5891 node tests/squads.mjs
// SHOTS=<dir> saves a picture of each place.
// It fails when the bar does not show all seven places, or when a page stops with an error or scrolls sideways.
// It fails when Rules or Proposals show a team's data to a person who is not a member.
// It fails when a page shows a banned word.
import path from 'node:path';
import { createRequire } from 'node:module';
const require = createRequire(path.resolve(process.env.PLAYWRIGHT_FROM ?? '.') + '/');
const { chromium } = require('playwright');

const base = process.env.MANDATE_URL ?? 'http://127.0.0.1:5891';
const shots = process.env.SHOTS ?? '';
const A = 'Standin' + 'Squads' + 'Team' + 'ForTheCheck' + '1'.repeat(14);
const VAULT = 'Standin' + 'Vau1t' + 'ForTheCheck' + '2'.repeat(16);
const YOU = 'Standin' + 'Member' + 'ForTheCheck' + '3'.repeat(16);
const OTHER = 'Standin' + 'Other' + 'ForTheCheck' + '4'.repeat(16);
const PROPOSER = 'Standin' + 'Proposer' + 'ForTheCheck' + '5'.repeat(13);
const VAULT2 = 'Standin' + 'Vau1t' + 'ForTheCheck' + '6'.repeat(16);
const STRANGER = 'Standin' + 'Stranger' + 'ForTheCheck' + '7'.repeat(14);
const SOL = 'So' + '1'.repeat(41) + '2';
const now = new Date().toISOString();
const ago = (d) => new Date(Date.now() - d * 864e5).toISOString();

const members = (you) => ({
  multisig: A, vault: VAULT, name: '', kept: false, team_id: null, threshold: 1, voters: 2, members_count: 3,
  time_lock_seconds: 0, time_lock_words: 'No time lock: an approved proposal can be carried out at once.',
  settings_words: "Changing members or the threshold needs the members' approval in Squads.",
  sentence: '3 members, 2 of whom can approve. 1 must approve a proposal.',
  members: [
    { address: YOU, permissions: ['initiate', 'vote', 'execute'], permission_words: 'Proposes, approves and carries out', last_signed_at: ago(5), last_signed_words: 'Last signed 2 Dec', you: you === YOU },
    { address: OTHER, permissions: ['vote'], permission_words: 'Approves only', last_signed_at: null, last_signed_words: 'Not signed in 90 days', you: you === OTHER },
    { address: PROPOSER, permissions: ['initiate'], permission_words: 'Proposes only', last_signed_at: null, last_signed_words: 'Not signed in 90 days', you: false }
  ],
  you_member: you === YOU, signed_in: !!you, read_at: now, read_words: 'Read from Solana 7 Dec, 14:02 UTC',
  history_words: "Last signed is read from this team's transactions of the last 90 days."
});
const vaults = {
  multisig: A, total_usd: 12840.5, sentence: '$12,841 in 2 vaults.', read_at: now,
  vaults: [
    { index: 0, name: 'Vault 1', address: VAULT, total_usd: 12000, share: 0.935, coins: [{ mint: SOL, symbol: 'SOL', name: 'Solana', amount: 40, value_usd: 7000 }, { mint: 'StandinUSDCmint', symbol: 'USDC', name: 'USD Coin', amount: 5000, value_usd: 5000 }], more: 0, state: 'ok', sentence: '', read_at: now },
    { index: 1, name: 'Vault 2', address: VAULT2, total_usd: 840.5, share: 0.065, coins: [{ mint: 'StandinJUPmint', symbol: 'JUP', name: 'Jupiter', amount: 1200, value_usd: 840.5 }], more: 0, state: 'ok', sentence: '', read_at: now }
  ]
};
const item = (i, kind, words, prop) => ({ signature: `StandinSig${i}`.padEnd(88, '1'), at: ago(i), kind, words, moves: [], proposal: prop, failed: false, explorer: `https://solscan.io/tx/StandinSig${i}` });
const activity = {
  multisig: A, vault: VAULT, vault_index: 0, vaults: vaults.vaults.map(({ index, name, address }) => ({ index, name, address })), since: ago(90),
  items: [
    item(1, 'swap', 'Swapped 1 SOL for 142.5 USDC', { index: 3, proposed_by: PROPOSER, signed_by: [YOU], carried_out_by: YOU, words: 'Proposal 3 · proposed by Stan…5555 · signed by Stan…3333' }),
    item(2, 'in', 'Received 5,000 USDC', null),
    item(3, 'out', 'Sent 2 SOL', { index: 2, proposed_by: YOU, signed_by: [YOU], carried_out_by: YOU, words: 'Proposal 2 · proposed by Stan…3333 · signed by Stan…3333' }),
    item(4, 'other', 'No coins moved in or out of this vault', null)
  ],
  counts: { in: 1, out: 1, swap: 1, failed: 0, other: 1 }, sentence: 'In 90 days: 1 coming in, 1 going out, 1 swap and 1 with no coins moved.', next: null, read_back_to: ago(4), complete: true, read_at: now
};
const chain = {
  multisig: A, threshold: 1, read_at: now, sentence: '1 proposal is waiting for your signers.', note: "The team's own proposals, read from Solana. Mandate does not propose, sign or carry out.",
  closed_note: 'A proposal the team closed in Squads is no longer on Solana and is not listed.', all: 3,
  counts: { waiting: 1, approved: 0, executed: 1, rejected: 0, cancelled: 0 }, squads_url: 'https://app.squads.so/squads/x/transactions',
  proposals: [
    { index: 4, kind: 'vault', status: 'waiting', status_words: 'Waiting for signers', status_at: ago(0.2), creator: PROPOSER, approved: [], rejected: [], cancelled: [], have: 0, needed: 1, signatures_words: '0 of the 1 signature needed', vault_index: 0, squads_url: 'https://app.squads.so/squads/x/transactions' },
    { index: 3, kind: 'vault', status: 'executed', status_words: 'Carried out', status_at: ago(1), creator: PROPOSER, approved: [YOU], rejected: [], cancelled: [], have: 1, needed: 1, signatures_words: '1 of the 1 signature needed', vault_index: 0, squads_url: 'https://app.squads.so/squads/x/transactions' },
    { index: 2, kind: 'vault', status: 'executed', status_words: 'Carried out', status_at: ago(3), creator: YOU, approved: [YOU], rejected: [], cancelled: [], have: 1, needed: 2, signatures_words: '1 signature, enough when it was approved', threshold_note: 'It was approved when fewer signatures were needed; 2 of 2 must approve now.', vault_index: 0, squads_url: 'https://app.squads.so/squads/x/transactions' }
  ]
};
const part = (id, name, grade, words, line) => ({ id, name, grade, grade_words: words, line, say: '', retry: false });
const report = {
  version: 1, address: A, address_short: 'Stan…1111', kind: 'squads', kind_words: 'Squads', multisig: A, vault: VAULT, vault_short: 'Stan…2222', vault_index: 0,
  as_of: ago(1), as_of_words: '6 Dec, 19:51 UTC', verdict: { sentence: '1 of 4 parts of this Squads needs work.', sub: 'Too few signers must approve.', need_work: 1, could_not_check: 0, fix_ready: false },
  parts: [part('signing', 'Who must sign', 'work', 'Needs work', 'One signature moves everything.'), part('money', 'Money', 'good', 'Good', 'Spread across coins.'), part('runway', 'Runway', 'good', 'Good', 'Covers a year.'), part('days', 'On a bad market day', 'days', 'Checked', 'It would have fallen 9%.')],
  signing: { rows: [], change: [] }, money: { total: { value: 12000, unit: 'usd', display: '$12,000' }, largest: null, stablecoins: null, holdings: [], not_read: [] }, runway: {}, market_days: [], fix: { status: 'none' }, done: ['signing', 'money', 'runway', 'days'], sources: []
};
const checkup = { id: 'standin-checkup', address: A, kind: 'squads', status: 'ready', error: '', step: '', step_sentence: '', step_detail: {}, reads: [], waiting: 0, report, retries: 0, facts_base: '', created_at: ago(1), finished_at: ago(1), mine: false, share: null, shared: false };
const wallet = { state: 'ready', wallet: 'Stan…2222', sentence: 'The treasury holds 2 coins.', sub: '', read_at: now, checked_at: now, total_usd: 12000, total_of: 2, count: 2, shown: 2, cap: 12, capped: false, owner: false, judged: [], listed: [], writing: 0, since: null, skipped: '', left_out: [], rules: null, counts: { total: 2, researched: 0 }, kept: false };

// A kept team: its treasury, rules and one open suggestion, as the core gives them to a member.
const TEAM = 7;
const treasury = { name: 'Standin Team', multisig: A, vault: VAULT, threshold: 1, signers: 2, members: [], read_at: now, status: 'ok', warning: null };
const brokenLine = {
  id: 11, line_id: 'largest', number: 1, metric: 'largest_position_share', op: 'lte', threshold: 0.4, unit: 'share', severity: 'act', state: 'breached',
  sentence: 'No single token is more than 40% of the treasury', consecutive_checks: 3, trip_count: 3, gauge: { breached: true, max: 1, min: 0, threshold: 0.4, threshold_label: '40%', value: 1 },
  reading: { at: now, display: '100%', fact: null, reason: null, sentence: 'SOL is 100% of the treasury.', value: 1 }, open_breach: { breach_id: 1, run_id: 1, suggestion_id: null, station: 'breached' },
  suggestion_id: null, no_suggestion: 'No change is suggested for this rule: the treasury holds $0.062, too little for a sale.', series: []
};
const policy = { in_force_since: ago(10), last_check: { at: now, id: 1, status: 'done', trigger: 'hourly' }, lifecycle: null, lines: [brokenLine], vault_total_usd: 12840.5, series_to: now };
let thresholdRow = false;
const threshold = (state) => ({
  id: 1, kind: 'threshold', state, state_words: 'Open', title: 'Raise the threshold to 2 of 3',
  why: { rule: null, rule_number: null, reading: 'Read from Solana on 7 Dec, 23:04 UTC: 1 of 3 signers must approve.', after: 'Then 2 of 3 must approve.', now: '1 of 3', target: '2 of 3', sentence: 'Read from Solana on 7 Dec, 23:04 UTC: 1 of 3 signers must approve. Then 2 of 3 must approve.', fact_ids: [] },
  values: [{ label: 'Threshold', value: '2', copy: '2' }], steps: ['Open this team in the Squads app.', 'Go to Settings, then Threshold.', 'Enter 2 and create the proposal.'],
  squads_url: 'https://app.squads.so/squads/x/home', line: 'Mandate suggests the change; a member proposes and approves it in Squads.', created_at: ago(0.1), ended_at: null, ended_by: null
});
const suggestion = (state) => thresholdRow ? threshold(state) : ({
  id: 1, kind: 'sell', state, state_words: state === 'open' ? 'Open' : 'Dismissed by Stan…3333 on 7 Dec, 14:05 UTC.',
  title: 'Sell 16 SOL from Vault 1 for about 2,280 USDC',
  why: { rule: 'No single token is more than 40% of the treasury.', rule_number: 1, investigation: { heading: 'Why Mandate suggests this', text: 'Mandate looked at the last 90 days. SOL fell by a third twice in that time, and the team holds nothing else.', sources: [{ name: 'Solana', at: now, words: 'Solana, read 8 Dec 14:00 UTC' }, { name: 'CoinGecko', at: now, words: 'CoinGecko, read 8 Dec 14:00 UTC' }], at: now, at_words: '8 Dec, 14:00 UTC', decision: 'escalate' }, reading: 'SOL is 62% of the treasury, read from Solana on 7 Dec, 13:00 UTC.', after: 'Selling 16 SOL brings it to about 40%, within your limit.', sentence: "Your team's rule says no single token is more than 40% of the treasury. SOL is 62% of the treasury, read from Solana on 7 Dec, 13:00 UTC. Selling 16 SOL brings it to about 40%, within your limit.", fact_ids: [] },
  values: [{ label: 'Vault', value: 'Vault 1', copy: VAULT }, { label: 'Sell', value: '16 SOL', copy: '16' }, { label: 'For', value: 'USDC', copy: 'StandinUSDCmint' }, { label: 'Accept at least', value: '2,270 USDC', copy: '2270' }, { label: 'Slippage', value: '0.5%', copy: '0.5' }],
  steps: ['Open this team in Squads.', 'Start a swap from Vault 1 with the values above.', 'Create the proposal; members approve it; a member who can execute carries it out.'],
  squads_url: 'https://app.squads.so/squads/x/home', line: 'Mandate suggests the change; a member proposes and approves it in Squads.',
  created_at: ago(0.1), ended_at: state === 'open' ? null : now, ended_by: state === 'open' ? null : YOU
});

const VISITORS = [
  { who: 'signed out', me: null },
  { who: 'not a member', me: STRANGER },
  { who: 'member, not kept', me: YOU },
  { who: 'member, kept', me: YOU, kept: true }
];
// Every tab reads the members quickly to know it is a Squads. Only the Members page also asks when each member last signed.
let fullAsked = false;
const PLACES = [['', 'Overview'], ['/checkup', 'Check-up'], ['/coins', 'Treasury research'], ['/members', 'Members'], ['/activity', 'Activity'], ['/rules', 'Rules'], ['/suggestions', 'Suggestions']];
const NEVER = /\b(multisig|PDA|program account|account index|transaction index|lamports?|undefined|null|NaN)\b|Mandate's key|agent key|only ever proposes/i;

const b = await chromium.launch();
let bad = 0;
const say = (who, w, place, what) => { bad++; console.log(`${who} ${w}px ${place || 'Overview'}: ${what}`); };
for (const v of VISITORS) {
  for (const [w, h] of [[1440, 900], [390, 844]]) {
    const ctx = await b.newContext({ viewport: { width: w, height: h } });
    const p = await ctx.newPage();
    let stops = 0;
    // signed out at the desk: the Members page first hears that last signed is still being read
    const pendingOnce = v.me === null && w === 1440;
    let pendingSent = false;
    let dismissed = false;
    const errs = [];
    p.on('pageerror', (e) => errs.push(String(e)));
    const tref = { id: TEAM, name: 'Standin Team', multisig: A };
    const me = v.me ? { access: 'member', role: null, signed_in: true, subject: v.me, team: v.kept ? tref : null, teams: v.kept ? [tref] : [] } : { access: 'viewer', role: null, signed_in: false, subject: null, team: null, teams: [] };
    await p.route((u) => u.pathname.startsWith('/api/') || u.pathname.startsWith('/auth/'), (r) => {
      const u = new URL(r.request().url());
      const q = u.pathname;
      const json = (x, status = 200) => r.fulfill({ status, json: x });
      if (q === '/api/me') return json(me);
      if (v.kept && q.startsWith(`/api/t/${TEAM}/`)) {
        const rest = q.slice(`/api/t/${TEAM}/`.length);
        if (rest === 'treasury') return json(treasury);
        if (rest === 'policy' || rest.startsWith('policy?')) return json(policy);
        if (rest === 'me') return json(me);
        if (rest === 'controls') return json({ killed: false, killed_at: null, killed_by: null, killed_by_service: false, parts: [], limits: { max_proposal_usd: 15000, max_proposals_per_day: 1, expiry_hours: 72 } });
        if (rest === 'looked-into') return json([{ kind: 'signers', decision: 'decline', rule_number: null, rule: null, reason: 'The team signs almost every day, so one more approval would slow it more than it protects.', sentence: 'Mandate looked into it and suggests no change: The team signs almost every day, so one more approval would slow it more than it protects.', sources: [], at: now, at_words: '8 Dec, 14:00 UTC' }]);
        if (rest === 'suggestions') return json([suggestion(dismissed ? 'dismissed' : 'open')]);
        if (rest === 'suggestions/1') return json(suggestion(dismissed ? 'dismissed' : 'open'));
        if (rest === 'suggestions/1/dismiss' && r.request().method() === 'POST') return ((dismissed = true), json(suggestion('dismissed')));
        if (rest.startsWith('activity')) return json([]);
      }
      if (q === '/api/policy/metrics') return json([]);
      if (q === '/api/me/squads') return v.me ? json({ squads: [], looked_at: now }) : json({ error: 'sign_in', sentence: 'Sign in.' }, 401);
      if (q === '/api/resolve') return json({ kind: 'squads', id: A });
      if (q === `/api/squads/${A}/members`) {
        // only the Members page waits for when each member last signed
        const quick = u.searchParams.get('signed') === '0';
        if (!quick) fullAsked = true;
        if (!quick && !p.url().endsWith('/members')) say(v.who, 0, new URL(p.url()).pathname, 'a page asked when each member last signed, which only Members needs');
        // the first slow read, once per visitor at the desk width: last signed is still being read
        if (!quick && pendingOnce && !pendingSent) return ((pendingSent = true), json({ ...members(v.me), signed_pending: true, history_words: 'Mandate is reading from Solana when each member last signed. It shows here in a minute.', members: members(v.me).members.map((x) => ({ ...x, last_signed_at: null, last_signed_words: '' })) }));
        return json(members(v.me));
      }
      if (q === `/api/squads/${A}/vaults`) return json(vaults);
      if (q === `/api/squads/${A}/activity`) return json(activity);
      if (q === `/api/squads/${A}/proposals/solana`) return json(chain);
      if (q === `/api/squads/${A}/coins`) return json(wallet);
      if (q === `/api/squads/${A}`) return json({ kind: 'squads', address: A, kept: false });
      if (q === '/api/checkups/latest') return json({ id: 'standin-checkup', at: ago(1), status: 'ready', address: A, kind: 'squads' });
      if (q === '/api/checkups/standin-checkup/share' && r.request().method() === 'DELETE') return (stops++, json({ ok: true }));
      if (q === '/api/checkups/standin-checkup') return json({ ...checkup, mine: !!v.me && !v.kept, can_share: !!v.me && (v.me === YOU || !v.kept), share: v.me === YOU && !stops ? { token: 'standin-token', path: '/r/standin-token', views: 0, made_at: now } : null });
      if (q === '/api/shares/standin-token') return json({ ...checkup, id: '', mine: false, shared: true });
      if (q === '/api/checkups') return json({ error: 'limit', sentence: 'The check-up is a stand-in here.' }, 429);
      if (q === '/api/mode') return json({ mode: 'live', check_minutes: 60, checkup: { reads_addresses: true } });
      return json({ error: 'not_found', sentence: 'Not in this check.' }, 404);
    });
    for (const [suffix, label] of PLACES) {
      errs.length = 0;
      fullAsked = false;
      await p.goto(`${base}/check/${A}${suffix}`, { waitUntil: 'networkidle' });
      await p.waitForFunction(() => !document.querySelector('main [aria-busy="true"]') && !document.querySelector('main .wait'), null, { timeout: 15000 }).catch(() => {});
      await p.waitForTimeout(250);
      const tabs = await p.locator('nav.teambar .tl a').allInnerTexts();
      const main = await p.evaluate(() => document.querySelector('main')?.innerText ?? '');
      const wide = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (errs.length) say(v.who, w, suffix, `page error: ${errs[0]}`);
      if (suffix === '/members' && !fullAsked) say(v.who, w, suffix, 'the Members page did not ask when each member last signed');
      if (wide > 0) say(v.who, w, suffix, `scrolls sideways by ${wide}px`);
      const names = tabs.map((t) => t.replace(/\d+$/, '').trim());
      for (const [, l] of PLACES) if (!names.includes(l)) say(v.who, w, suffix, `the bar has no "${l}" (has ${names.join(', ') || 'nothing'})`);
      const here = await p.locator('nav.teambar a[aria-current="page"]').innerText().catch(() => '');
      if (here.replace(/\d+$/, '').trim() !== label) say(v.who, w, suffix, `the bar marks "${here}" instead of "${label}"`);
      const seen = await p.evaluate(() => {
        const tl = document.querySelector('nav.teambar .tl'), a = tl?.querySelector('[aria-current="page"]');
        if (!tl || !a) return true;
        const t = tl.getBoundingClientRect(), r = a.getBoundingClientRect();
        return r.left >= t.left - 1 && r.right <= t.right + 1;
      });
      if (!seen) say(v.who, w, suffix, 'the current place is not fully in view in the bar');
      const m = main.match(NEVER);
      if (m) say(v.who, w, suffix, `says "${m[0]}"`);
      if (/could not open this Squads/.test(main)) say(v.who, w, suffix, 'the page stopped');
      if (suffix === '/rules' && v.me !== YOU && !/Sign in with a member wallet to keep rules/.test(main)) say(v.who, w, suffix, 'does not ask for a member wallet');
      if (suffix === '/suggestions' && v.me !== YOU && !/Sign in with a member wallet to see Mandate.s suggestions/.test(main)) say(v.who, w, suffix, 'does not ask for a member wallet');
      if (suffix === '/suggestions' && v.me === YOU && !(/Proposal 4/.test(main) && /Proposal 2\b/.test(main))) say(v.who, w, suffix, "a member does not see the team's own proposals");
      if (suffix === '/suggestions' && v.me === YOU && !/fewer signatures were needed; 2 of 2 must approve now/.test(main)) say(v.who, w, suffix, 'a proposal approved under a lower threshold does not say so');
      if (suffix === '/suggestions' && v.me === YOU && !v.kept && !/Mandate suggests nothing for this team yet/.test(main)) say(v.who, w, suffix, 'a member of a team nobody keeps is not told nothing is suggested');
      if (suffix === '/rules' && v.me === YOU && !v.kept && !/Choose rules to keep/.test(main)) say(v.who, w, suffix, 'a member is not offered rules to keep');
      if (v.kept && suffix === '' && !/A change is suggested/.test(main)) say(v.who, w, suffix, 'the Overview does not show the open suggestion');
      if (v.kept && (suffix === '' || suffix === '/rules') && !/too little for a sale/.test(main)) say(v.who, w, suffix, "a broken rule does not say why no change is suggested for it");
      if (v.kept && suffix === '/rules' && !/For who must sign, Mandate looked into it and suggests no change/.test(main)) say(v.who, w, suffix, "Rules does not say Mandate looked into who must sign");
      if (v.kept && suffix === '/rules' && !/1 is broken\./.test(main)) say(v.who, w, suffix, 'the Rules heading does not say what is broken');
      if (v.kept && suffix === '/rules' && /A change is suggested for it/.test(main)) say(v.who, w, suffix, 'the Rules lede pairs the broken rule with a change for something else');
      if (v.kept && suffix === '/suggestions' && !/One suggested change is open/.test(main)) say(v.who, w, suffix, 'the open suggestion is not counted');
      if (v.kept && suffix === '/suggestions') {
        // One suggestion: the values to enter, the steps, and Open this team in Squads. A member dismisses it.
        await p.goto(`${base}/check/${A}/suggestions/1`, { waitUntil: 'networkidle' });
        await p.waitForTimeout(250);
        const one = await p.evaluate(() => document.querySelector('main')?.innerText ?? '');
        const wide1 = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
        if (wide1 > 0) say(v.who, w, '/suggestions/1', `scrolls sideways by ${wide1}px`);
        if ((one.match(/SOL is 62% of the treasury/g) ?? []).length !== 1) say(v.who, w, '/suggestions/1', 'the reading prints more than once');
        for (const want of [/Why Mandate suggests this/i, /SOL fell by a third twice/, /CoinGecko, read 8 Dec 14:00 UTC/, /Sell 16 SOL from Vault 1 for about 2,280 USDC/, /brings it to about 40%, within your limit/, /What to enter in Squads/i, /Accept at least/, /The steps in Squads/i, /Open this team in Squads/, /Mandate suggests the change; a member proposes and approves it in Squads/, /Mandate holds no key/])
          if (!want.test(one)) say(v.who, w, '/suggestions/1', `does not say ${want}`);
        const bad1 = one.match(NEVER);
        if (bad1) say(v.who, w, '/suggestions/1', `says "${bad1[0]}"`);
        if (shots) await p.screenshot({ path: `${shots}/kept-${w}-suggestion.png`, fullPage: true });
        // A threshold row: the core sends the reading and the after as figures, and they print as Now → After.
        thresholdRow = true;
        await p.goto(`${base}/check/${A}/suggestions/1`, { waitUntil: 'networkidle' });
        await p.waitForTimeout(250);
        const th = await p.evaluate(() => document.querySelector('main')?.innerText ?? '');
        if (!/Now\s*1 of 3[\s\S]*After\s*2 of 3/i.test(th) || /1 of 3 2 of 3/.test(th)) say(v.who, w, '/suggestions/1', 'a threshold row does not print Now → After');
        if (shots) await p.screenshot({ path: `${shots}/kept-${w}-threshold.png`, fullPage: true });
        thresholdRow = false;
        await p.goto(`${base}/check/${A}/suggestions/1`, { waitUntil: 'networkidle' });
        await p.waitForTimeout(250);
        await p.getByRole('button', { name: 'Dismiss this suggestion' }).click();
        await p.waitForTimeout(300);
        if (!(await p.getByText(/Dismissed by/).first().isVisible()) || (await p.getByRole('button', { name: 'Dismiss this suggestion' }).count())) say(v.who, w, '/suggestions/1', 'dismissing does not end the suggestion');
        dismissed = false;
      }
      if (suffix === '/members' && pendingOnce) {
        if (!/Mandate is reading from Solana when each member last signed/.test(main)) say(v.who, w, suffix, 'a pending read does not say it is reading');
        await p.waitForTimeout(4_000);
        const later = await p.evaluate(() => document.querySelector('main')?.innerText ?? '');
        if (!/Last signed 2 Dec/.test(later)) say(v.who, w, suffix, 'last signed does not arrive after the pending read');
      }
      if (suffix === '/checkup' && v.me === YOU) {
        // The maker's sharing: not opened yet. Stop sharing waits 10 seconds with Undo, then ends the link.
        if (!/Shared as a read-only link, not opened yet\./.test(main)) say(v.who, w, suffix, 'the maker does not see an unopened link as "not opened yet"');
        if (shots) await p.locator('.sharing').screenshot({ path: `${shots}/${w}-sharing.png` });
        await p.getByRole('button', { name: 'Stop sharing' }).click();
        if (!(await p.getByText('Sharing stopped. The link no longer opens.').isVisible())) say(v.who, w, suffix, 'Stop sharing says nothing');
        if (shots) await p.locator('.sharing').screenshot({ path: `${shots}/${w}-sharing-stopped.png` });
        if (await p.getByRole('button', { name: 'Share this check-up' }).count()) say(v.who, w, suffix, 'Share this check-up shows while Undo can still bring the old link back');
        await p.getByRole('button', { name: 'Undo' }).click();
        if (!(await p.getByRole('button', { name: 'Stop sharing' }).isVisible())) say(v.who, w, suffix, 'Undo does not bring the link back');
        await p.getByRole('button', { name: 'Stop sharing' }).click();
        await p.waitForTimeout(12_000);
        if (stops !== 1) say(v.who, w, suffix, `the link was ended ${stops} times after 10 seconds`);
        if (!(await p.getByRole('button', { name: 'Share this check-up' }).isVisible()) || (await p.getByRole('button', { name: 'Undo' }).count())) say(v.who, w, suffix, 'after 10 seconds there is no Share this check-up, or still an Undo');
      }
      if (shots) await p.screenshot({ path: `${shots}/${v.who.replace(/\W+/g, '-')}-${w}-${label.replace(/\W+/g, '-')}.png`, fullPage: true });
    }
    // The shared link: read-only. It says that it is shared, and offers no new check.
    errs.length = 0;
    await p.goto(`${base}/r/standin-token`, { waitUntil: 'networkidle' });
    await p.waitForTimeout(300);
    const sh = await p.evaluate(() => document.querySelector('main')?.innerText ?? '');
    if (errs.length) say(v.who, w, '/r', `page error: ${errs[0]}`);
    if (!/A shared check-up/i.test(sh) || /Check it again|Share this check-up/.test(sh)) say(v.who, w, '/r', 'the shared link is not a read-only shared check-up');
    if (shots) await p.screenshot({ path: `${shots}/${v.who.replace(/\W+/g, '-')}-${w}-shared.png`, fullPage: true });
    await ctx.close();
  }
}
await b.close();
console.log(bad ? `${bad} problems` : 'Every place of the Squads opens for every visitor at both widths.');
process.exit(bad ? 1 : 0);
