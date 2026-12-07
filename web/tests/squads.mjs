// One Squads, all seven places, for four visitors: signed out; signed in, not a member; a member of a Squads nobody
// keeps; a member of a kept team. At 1440 and 390 wide. Every answer about the Squads is a stand-in made here (made-up
// addresses), so the check reads nothing from Solana and starts no check-up:
//   PLAYWRIGHT_FROM=<dir with node_modules/playwright> MANDATE_URL=http://127.0.0.1:5891 node tests/squads.mjs
// SHOTS=<dir> saves a picture of each place. It fails when the bar does not show all seven places, a page stops with an
// error, a page scrolls sideways, Rules or Proposals show a team's own data to someone who is not a member, or a page
// says one of the words users never see.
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
const AGENT = 'Standin' + 'Agent' + 'ForTheCheck' + '5'.repeat(16);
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
    { address: YOU, permissions: ['initiate', 'vote', 'execute'], permission_words: 'Proposes, approves and carries out', agent: false, agent_words: '', agent_extra: false, last_signed_at: ago(5), last_signed_words: 'Last signed 2 Dec', you: you === YOU },
    { address: OTHER, permissions: ['vote'], permission_words: 'Approves only', agent: false, agent_words: '', agent_extra: false, last_signed_at: null, last_signed_words: 'Not signed in 90 days', you: you === OTHER },
    { address: AGENT, permissions: ['initiate'], permission_words: 'Proposes only', agent: true, agent_words: "Mandate's key. It can only propose: it cannot approve, carry out or change members.", agent_extra: false, last_signed_at: null, last_signed_words: 'Not signed in 90 days', you: false }
  ],
  agent: AGENT, you_member: you === YOU, signed_in: !!you, read_at: now, read_words: 'Read from Solana 7 Dec, 14:02 UTC',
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
    item(1, 'swap', 'Swapped 1 SOL for 142.5 USDC', { index: 3, proposed_by: AGENT, proposed_by_mandate: true, signed_by: [YOU], carried_out_by: YOU, words: 'Proposal 3 · proposed by Stan…ck5 (Mandate\'s key) · signed by Stan…3333' }),
    item(2, 'in', 'Received 5,000 USDC', null),
    item(3, 'out', 'Sent 2 SOL', { index: 2, proposed_by: YOU, proposed_by_mandate: false, signed_by: [YOU], carried_out_by: YOU, words: 'Proposal 2 · proposed by Stan…3333 · signed by Stan…3333' }),
    item(4, 'other', 'No coins moved in or out of this vault', null)
  ],
  counts: { in: 1, out: 1, swap: 1, other: 1 }, sentence: 'In 90 days: 1 in, 1 out, 1 swap and 1 with no coins moved.', next: null, read_back_to: ago(4), complete: true, read_at: now
};
const chain = {
  multisig: A, threshold: 1, agent: AGENT, read_at: now, sentence: '1 proposal is waiting for your signers.', note: 'Mandate only ever proposes; a person approves in Squads.',
  closed_note: 'A proposal the team closed in Squads is no longer on Solana and is not listed.', mandate: 2, all: 3,
  counts: { waiting: 1, approved: 0, executed: 1, rejected: 0, cancelled: 0 }, squads_url: 'https://app.squads.so/squads/x/transactions',
  proposals: [
    { index: 4, kind: 'vault', status: 'waiting', status_words: 'Waiting for signers', status_at: ago(0.2), creator: AGENT, by_mandate: true, approved: [], rejected: [], cancelled: [], have: 0, needed: 1, signatures_words: '0 of 1 signature', vault_index: 0, squads_url: 'https://app.squads.so/squads/x/transactions', number: null, what: '' },
    { index: 3, kind: 'vault', status: 'executed', status_words: 'Carried out', status_at: ago(1), creator: AGENT, by_mandate: true, approved: [YOU], rejected: [], cancelled: [], have: 1, needed: 1, signatures_words: '1 of 1 signature', vault_index: 0, squads_url: 'https://app.squads.so/squads/x/transactions', number: null, what: '' },
    { index: 2, kind: 'vault', status: 'executed', status_words: 'Carried out', status_at: ago(3), creator: YOU, by_mandate: false, approved: [YOU], rejected: [], cancelled: [], have: 1, needed: 1, signatures_words: '1 of 1 signature', vault_index: 0, squads_url: 'https://app.squads.so/squads/x/transactions', number: null, what: '' }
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

const VISITORS = [
  { who: 'signed out', me: null },
  { who: 'not a member', me: STRANGER },
  { who: 'member, not kept', me: YOU }
];
const PLACES = [['', 'Overview'], ['/checkup', 'Check-up'], ['/coins', 'Treasury research'], ['/members', 'Members'], ['/activity', 'Activity'], ['/rules', 'Rules'], ['/proposals', 'Proposals']];
const NEVER = /\b(multisig|PDA|program account|account index|transaction index|lamports?|undefined|null|NaN)\b/i;

const b = await chromium.launch();
let bad = 0;
const say = (who, w, place, what) => { bad++; console.log(`${who} ${w}px ${place || 'Overview'}: ${what}`); };
for (const v of VISITORS) {
  for (const [w, h] of [[1440, 900], [390, 844]]) {
    const ctx = await b.newContext({ viewport: { width: w, height: h } });
    const p = await ctx.newPage();
    let stops = 0;
    const errs = [];
    p.on('pageerror', (e) => errs.push(String(e)));
    const me = v.me ? { access: 'member', role: null, signed_in: true, subject: v.me, team: null, teams: [] } : { access: 'viewer', role: null, signed_in: false, subject: null, team: null, teams: [] };
    await p.route((u) => u.pathname.startsWith('/api/') || u.pathname.startsWith('/auth/'), (r) => {
      const u = new URL(r.request().url());
      const q = u.pathname;
      const json = (x, status = 200) => r.fulfill({ status, json: x });
      if (q === '/api/me') return json(me);
      if (q === '/api/me/squads') return v.me ? json({ squads: [], looked_at: now }) : json({ error: 'sign_in', sentence: 'Sign in.' }, 401);
      if (q === '/api/resolve') return json({ kind: 'squads', id: A });
      if (q === `/api/squads/${A}/members`) return json(members(v.me));
      if (q === `/api/squads/${A}/vaults`) return json(vaults);
      if (q === `/api/squads/${A}/activity`) return json(activity);
      if (q === `/api/squads/${A}/proposals/solana`) return json(chain);
      if (q === `/api/squads/${A}/coins`) return json(wallet);
      if (q === `/api/squads/${A}`) return json({ kind: 'squads', address: A, kept: false });
      if (q === '/api/checkups/latest') return json({ id: 'standin-checkup', at: ago(1), status: 'ready', address: A, kind: 'squads' });
      if (q === '/api/checkups/standin-checkup/share' && r.request().method() === 'DELETE') return (stops++, json({ ok: true }));
      if (q === '/api/checkups/standin-checkup') return json({ ...checkup, mine: !!v.me, share: v.me === YOU && !stops ? { token: 'standin-token', path: '/r/standin-token', views: 0, made_at: now } : null });
      if (q === '/api/shares/standin-token') return json({ ...checkup, id: '', mine: false, shared: true });
      if (q === '/api/checkups') return json({ error: 'limit', sentence: 'The check-up is a stand-in here.' }, 429);
      if (q === '/api/mode') return json({ mode: 'live', check_minutes: 60, checkup: { reads_addresses: true } });
      return json({ error: 'not_found', sentence: 'Not in this check.' }, 404);
    });
    for (const [suffix, label] of PLACES) {
      errs.length = 0;
      await p.goto(`${base}/check/${A}${suffix}`, { waitUntil: 'networkidle' });
      await p.waitForFunction(() => !document.querySelector('main [aria-busy="true"]') && !document.querySelector('main .wait'), null, { timeout: 15000 }).catch(() => {});
      await p.waitForTimeout(250);
      const tabs = await p.locator('nav.teambar .tl a').allInnerTexts();
      const main = await p.evaluate(() => document.querySelector('main')?.innerText ?? '');
      const wide = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      if (errs.length) say(v.who, w, suffix, `page error: ${errs[0]}`);
      if (wide > 0) say(v.who, w, suffix, `scrolls sideways by ${wide}px`);
      const names = tabs.map((t) => t.replace(/\d+$/, '').trim());
      for (const [, l] of PLACES) if (!names.includes(l)) say(v.who, w, suffix, `the bar has no "${l}" (has ${names.join(', ') || 'nothing'})`);
      const here = await p.locator('nav.teambar a[aria-current="page"]').innerText().catch(() => '');
      if (here.replace(/\d+$/, '').trim() !== label) say(v.who, w, suffix, `the bar marks "${here}" instead of "${label}"`);
      const m = main.match(NEVER);
      if (m) say(v.who, w, suffix, `says "${m[0]}"`);
      if (/could not open this Squads/.test(main)) say(v.who, w, suffix, 'the page stopped');
      if ((suffix === '/rules' || suffix === '/proposals') && v.me !== YOU && !/Sign in with a member wallet to keep rules/.test(main)) say(v.who, w, suffix, 'does not ask for a member wallet');
      if (suffix === '/proposals' && v.me === YOU && !/Proposal 4/.test(main)) say(v.who, w, suffix, "a member does not see Mandate's proposals");
      if (suffix === '/proposals' && v.me === YOU && /Proposal 2\b/.test(main)) say(v.who, w, suffix, 'lists a proposal Mandate did not make');
      if (suffix === '/rules' && v.me === YOU && !/Choose rules to keep/.test(main)) say(v.who, w, suffix, 'a member is not offered rules to keep');
      if (suffix === '/checkup' && v.me === YOU) {
        // the maker's sharing: not opened yet; Stop sharing waits 10 seconds with Undo, then ends the link
        if (!/Shared as a read-only link, not opened yet\./.test(main)) say(v.who, w, suffix, 'the maker does not see an unopened link as "not opened yet"');
        if (shots) await p.locator('.sharing').screenshot({ path: `${shots}/${w}-sharing.png` });
        await p.getByRole('button', { name: 'Stop sharing' }).click();
        if (!(await p.getByText('Sharing stopped. The link no longer opens.').isVisible())) say(v.who, w, suffix, 'Stop sharing says nothing');
        if (shots) await p.locator('.sharing').screenshot({ path: `${shots}/${w}-sharing-stopped.png` });
        if (await p.getByRole('button', { name: 'Share this check-up' }).count()) say(v.who, w, suffix, 'Share this check-up shows while Undo can still bring the old link back');
        await p.getByRole('button', { name: 'Undo' }).click();
        if (!(await p.getByRole('button', { name: 'Stop sharing' }).isVisible())) say(v.who, w, suffix, 'Undo does not bring the link back');
        await p.getByRole('button', { name: 'Stop sharing' }).click();
        await p.waitForTimeout(10_500);
        if (stops !== 1) say(v.who, w, suffix, `the link was ended ${stops} times after 10 seconds`);
        if (!(await p.getByRole('button', { name: 'Share this check-up' }).isVisible()) || (await p.getByRole('button', { name: 'Undo' }).count())) say(v.who, w, suffix, 'after 10 seconds there is no Share this check-up, or still an Undo');
      }
      if (shots) await p.screenshot({ path: `${shots}/${v.who.replace(/\W+/g, '-')}-${w}-${label.replace(/\W+/g, '-')}.png`, fullPage: true });
    }
    // the shared link: read-only, says it was shared, offers no re-check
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
