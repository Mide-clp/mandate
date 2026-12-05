// Dev only (?fixture=<state> on a check-up page): the designer's sample check-up (prototype data.js, MD.checkup) in
// the core's report shape (core/internal/checkup/report.go), so every state can be drawn on the dev server.
// Placeholder addresses that are not address-shaped; never in the built app (checkup.ts imports it only in dev).
// States: squads (default), wallet, partial, loading (or at0 to at4), failed, notfound, shared, limit, days (market
// days answered, as the core will give them).
import type { CheckupView, Figure, Report, Part, MarketDay } from './checkup';
import type { FactFull } from './types';
import { ApiError } from './api';

const F = (value: number, unit: string, display: string, ...ids: number[]): Figure => ({ value, unit, display, fact_ids: ids });
const SQ = 'Sqd8-fixture-squads-4mNo';
const TR = 'Vau3-fixture-treasury-t7Hc';
const WA = '9fJw-fixture-wallet-r2Td';
const AS_OF = '2026-12-03T14:00:00Z';
const P = (id: Part['id'], name: string, grade: Part['grade'], grade_words: string, line: string, say: string, retry = false): Part => ({ id, name, grade, grade_words, line, say, retry });
const DAYS: MarketDay[] = [
  { id: 'd1010', date: '10 October 2025', name: 'The October sell-off', what: 'The largest day of forced selling in crypto on record.', grade: 'not_checked', grade_words: 'Not checked yet', sentence: 'Mandate has not put these holdings through this day.' },
  { id: 'd0311', date: '11 March 2023', name: 'USDC slips to $0.88', what: "A bank holding USDC's reserves failed. USDC fell 12.3% before it recovered.", grade: 'not_checked', grade_words: 'Not checked yet', sentence: 'Mandate has not put these holdings through this day.' }
];
const H = (symbol: string, value: number | null, share: number | null, days: number | null, note = '', ids: number[] = []) => ({
  mint: 'mint-' + symbol, symbol, name: symbol, stable: symbol === 'USDC', amount: null, price_pools: null, price_market: null, price: null,
  value: value == null ? null : F(value, 'usd', '$' + value.toLocaleString('en-US'), ...ids.slice(0, 1)),
  share: share == null ? null : F(share, 'share', (share * 100).toFixed(1) + '%', ...ids.slice(1)),
  days_to_sell: days == null ? null : F(days, 'days', days < 1 ? 'Within a day' : days.toFixed(1) + ' days'), note, flag: 'ok'
});

const squads = (): Report => ({
  version: 1, address: SQ, address_short: 'Sqd8…4mNo', kind: 'squads', kind_words: 'Squads', multisig: SQ, vault: TR, vault_short: 'Vau3…t7Hc', vault_index: 0,
  sample: true, banner: null, as_of: AS_OF, as_of_words: '3 Dec 2026, 14:00 UTC',
  verdict: { sentence: '2 of 4 parts of this Squads need work. Mandate has a fix ready.', sub: 'Who must sign and money need work. Runway is good. The bad market day part is not checked yet. Select any number to see its source.', need_work: 2, could_not_check: 0, fix_ready: true },
  parts: [
    P('signing', 'Who must sign', 'work', 'Needs work', '2 of your 3 signers must approve before money moves.', 'That is below the Solana security standard, which asks for at least 3 of 5 for a treasury of $1.3 million. There is no waiting time before money moves.'),
    P('money', 'Money', 'work', 'Needs work', '52.0% of your treasury is in one token, ORBT.', 'Mandate suggests keeping any one token at 40% or less. Selling 3,790,000 ORBT, the fix below, would bring it to 39.9% and drop its price about 0.8%.'),
    P('runway', 'Runway', 'good', 'Good', 'Your stablecoins cover 11.4 months of spending.', 'That is $398,133 in stablecoins at $35,000 a month, the average that left the treasury over the last 90 days, apart from swaps.'),
    P('days', 'On a bad market day', 'not_checked', 'Not checked yet', 'Mandate has not put these holdings through the two days.', '')
  ],
  signing: {
    grade: 'work', line: '2 of your 3 signers must approve before money moves.', say: 'That is below the Solana security standard, which asks for at least 3 of 5 for a treasury of $1.3 million. There is no waiting time before money moves.',
    drift: 'Two signatures and no waiting time is how Drift was set up when it lost about $285 million on 1 April 2026.',
    rows: [
      { key: 'threshold', what: 'Signers who must approve', here: '2 of 3', standard: 'At least 3 of 5 for a treasury of $1 million to $10 million. Never one signer alone.', grade: 'work', formula: '' },
      { key: 'spare', what: 'Signers you could lose', here: '1', standard: 'More than 1, so one lost key cannot lock the treasury', grade: 'work', formula: '' },
      { key: 'timelock', what: 'Waiting time before money moves', here: 'None', standard: 'Up to 24 hours for a treasury under $10 million. 24 to 48 hours above that.', grade: 'good', formula: '' },
      { key: 'config', what: 'Who can change the signers', here: 'The signers together', standard: 'The same signatures as any payment', grade: 'good', formula: '' },
      { key: 'limits', what: 'Amounts a member can spend alone', here: 'None', standard: 'None on the main treasury', grade: 'good', formula: '' },
      { key: 'people', what: 'Each signer a different person, with a hardware wallet', here: 'Not shown on Solana', standard: 'Ask your signers', grade: 'unknown', formula: '' }
    ],
    change: ['Add 2 signers in Squads, so there are 5.', 'Then, as a separate change, require 3 signatures.', 'Not needed for a treasury this size, but worth having. Add a wait of up to 24 hours before money moves, with a way to cancel during it.'],
    needs_work: 2, tier: { name: '$1 million to $10 million', min_threshold: 3, min_signers: 5, min_time_lock_hours: 0, max_time_lock_hours: 24 },
    value_known: true, source: 'Solana Operational Security Standard', source_url: 'https://publish.obsidian.md/sos/standard/wiki/squads',
    facts: { threshold: [2], spare: [4], timelock: [3], config: [5], limits: [6], std: [7], drift: [8] }, config_authority: null, retry: false
  },
  money: {
    grade: 'work', prices_known: true, partial: false, line: '52.0% of your treasury is in one token, ORBT.', say: '', total: F(1284300, 'usd', '$1.3 million', 1), total_words: 'in the treasury',
    holdings: [H('ORBT', 667836, 0.52, 2.4, 'Over the 40% Mandate suggests', [11, 12]), H('USDC', 398133, 0.31, 0.1), H('SOL', 182371, 0.142, 0.1), H('LUMA', 35960, 0.028, null, 'One price only. No trading data since 12:00')],
    largest: { symbol: 'ORBT', mint: 'mint-ORBT', share: F(0.52, 'share', '52.0%', 12), limit: F(0.4, 'share', '40%'), above: true },
    stablecoins: F(398133, 'usd', '$398,133', 13),
    exit: { symbol: 'ORBT', mint: 'mint-ORBT', sell_amount: null, sell_value: null, price_move: F(1.5, 'percent', 'about 1.5%', 14), pool_depth: null, pool: '', sentence: '' },
    unpriced: [], not_read: null, could_not_check: [], limit: F(0.4, 'share', '40%')
  },
  runway: { grade: 'good', known: true, line: 'Your stablecoins cover 11.4 months of spending.', say: '', months: F(11.4, 'months', '11.4 months', 15), monthly_spend: F(35000, 'usd', '$35,000', 16), stablecoins: F(398133, 'usd', '$398,133', 13), minimum: F(9, 'months', '9 months'), scale_months: 18, spend_from: 'estimated', payments: 21, transactions_read: 140, days: 90, left_out: [], note: '', retry: false },
  market_days: DAYS,
  fix: {
    status: 'ready', status_words: 'Ready to propose', title: 'Sell 3,790,000 ORBT for at least 153,960 USDC', sentence: '', fixes: F(0.52, 'share', '52.0%', 12), sell_symbol: 'ORBT', sell_amount: F(3790000, 'tokens', '3,790,000'),
    buy_symbol: 'USDC', min_received: F(153960, 'tokens', '153,960'), worth: F(156000, 'usd', 'about $156,000', 19), after: F(0.399, 'share', '39.9%'), limit: F(0.4, 'share', '40%'), step: 1, steps: 1,
    path: ['Sign in with a wallet that can sign for this Squads, then choose your rules.', "Add the agent's key in Squads. Mandate only ever proposes; a person approves in Squads.", 'The agent proposes the fix. Your signers approve or reject it in Squads.']
  },
  done: ['signing', 'money', 'runway', 'days', 'fix'], sources: []
});

const wallet = (): Report => {
  const r = squads();
  return {
    ...r, address: WA, address_short: '9fJw…r2Td', kind: 'wallet', kind_words: 'Wallet', multisig: null, vault: WA, vault_short: '9fJw…r2Td', vault_index: null, signing: null,
    verdict: { sentence: '2 of 4 parts of this wallet need work. Mandate has a fix ready.', sub: 'Money and runway need work. The bad market day part is not checked yet. Mandate only checks who must sign for a Squads. Select any number to see its source.', need_work: 2, could_not_check: 0, fix_ready: true },
    parts: [
      P('signing', 'Who must sign', 'none', 'Not checked', 'One key controls this wallet.', 'Whoever holds that key can move everything. Mandate only checks who must sign for a Squads.'),
      P('money', 'Money', 'work', 'Needs work', '62.0% of your wallet is in one token, SOL.', 'Mandate suggests keeping any one token at 40% or less. SOL can be sold within a day at this size.'),
      P('runway', 'Runway', 'work', 'Needs work', 'Your stablecoins cover 4.3 months of spending.', 'That is $8,194 in stablecoins at $1,900 a month. Mandate suggests at least 9 months.'),
      r.parts[3]
    ],
    money: { ...r.money, total: F(48200, 'usd', '$48,200'), holdings: [H('SOL', 29884, 0.62, 0.1, 'Over the 40% Mandate suggests'), H('JUP', 10122, 0.21, 0.1), H('USDC', 8194, 0.17, 0.1)], largest: { symbol: 'SOL', mint: 'mint-SOL', share: F(0.62, 'share', '62.0%'), limit: F(0.4, 'share', '40%'), above: true }, exit: null, line: '62.0% of your wallet is in one token, SOL.' },
    runway: { ...r.runway, grade: 'work', months: F(4.3, 'months', '4.3 months'), monthly_spend: F(1900, 'usd', '$1,900'), stablecoins: F(8194, 'usd', '$8,194') },
    fix: { ...r.fix, status: 'yourself', status_words: 'You make it yourself', title: 'Sell 59 SOL for at least 10,420 USDC', fixes: F(0.62, 'share', '62.0%'), sell_symbol: 'SOL', sell_amount: F(59, 'tokens', '59'), min_received: F(10420, 'tokens', '10,420'), worth: F(10500, 'usd', 'about $10,500'), after: F(0.4, 'share', '40.0%'), path: [] }
  };
};

const partial = (): Report => {
  const r = squads();
  r.verdict = { sentence: '1 of 4 parts of this Squads needs work: too few signers must approve. 2 parts could not be fully checked. Mandate has a fix ready.', sub: 'Who must sign needs work. Money and one market day could not be fully checked. Select any number to see its source.', need_work: 1, could_not_check: 2, fix_ready: true };
  r.parts[1] = P('money', 'Money', 'unknown', 'Could not check', '53.5% of the tokens Mandate has prices for is in one token, ORBT.', 'CoinGecko has no price for LUMA, so it is left out of the shares. Mandate could not check how far a sale of ORBT would push its price down.', true);
  r.money = { ...r.money, grade: 'unknown', partial: true, line: r.parts[1].line, total: F(1248340, 'usd', '$1.2 million', 1), total_words: 'of the tokens Mandate has prices for; LUMA left out', unpriced: ['LUMA'],
    holdings: [H('ORBT', 667836, 0.535, 2.4, 'Over the 40% Mandate suggests', [11, 12]), H('USDC', 398133, 0.319, 0.1), H('SOL', 182371, 0.146, 0.1), H('LUMA', null, null, null, 'No price from CoinGecko. Left out of the total')],
    largest: { symbol: 'ORBT', mint: 'mint-ORBT', share: F(0.535, 'share', '53.5%', 12), limit: F(0.4, 'share', '40%'), above: true },
    exit: { symbol: 'ORBT', mint: 'mint-ORBT', sell_amount: null, sell_value: null, price_move: null, pool_depth: null, pool: '', sentence: '' },
    could_not_check: ['How far a sale would push the ORBT price down. CoinGecko did not say how much its biggest market holds at 14:00 UTC, and Mandate does not guess it.'] };
  r.fix = { ...r.fix, fixes: F(0.535, 'share', '53.5%', 12) };
  return r;
};

const answered = (): Report => {
  const r = squads();
  r.parts[3] = P('days', 'On a bad market day', 'days', '2 market days', 'You would have lost about $302,000 on 10 October 2025.', 'And about $122,000 on 11 March 2023. The fix would cut the first loss by about $64,200.');
  r.market_days = [
    { ...DAYS[0], grade: 'days', grade_words: '2 market days', sentence: '10 October 2025: this treasury would have fallen 23.5%, to $982,000. ORBT fell most.', lost: F(301800, 'usd', 'about $302,000', 17), says: 'The treasury would have lost about $302,000 in a day, 24% of it. Runway would not change: it is in USDC.',
      moves: [{ symbol: 'ORBT', move: F(-41.2, 'percent', '-41.2%') }, { symbol: 'SOL', move: F(-14.6, 'percent', '-14.6%') }, { symbol: 'USDC', move: F(0, 'percent', '0%') }, { symbol: 'LUMA', move: null }],
      runway_before: F(11.4, 'months', '11.4 months'), runway_after: F(11.4, 'months', '11.4 months'), fix_saves: F(64200, 'usd', 'about $64,200'), fix_line: 'With the fix, it would have lost about $64,200 less.', note: 'LUMA had no price that day, so it keeps its price at the check-up.' },
    { ...DAYS[1], grade: 'days', grade_words: '2 market days', sentence: '11 March 2023: this treasury would have fallen 9.5%, to $1.2 million. USDC fell most.', lost: F(121900, 'usd', 'about $122,000', 18), says: 'The treasury would have lost about $122,000, 9.5% of it, and runway would have dropped to 10.0 months for a day.',
      moves: [{ symbol: 'ORBT', move: F(-9.6, 'percent', '-9.6%') }, { symbol: 'SOL', move: F(-4.8, 'percent', '-4.8%') }, { symbol: 'USDC', move: F(-12.3, 'percent', '-12.3%') }, { symbol: 'LUMA', move: null }],
      runway_before: F(11.4, 'months', '11.4 months'), runway_after: F(10, 'months', '10.0 months'), fix_saves: F(-3900, 'usd', ''), fix_line: 'The fix would not help here: it moves money into USDC, the token that fell.', note: 'LUMA had no price that day, so it keeps its price at the check-up.' }
  ];
  return r;
};

const state = () => (typeof location === 'undefined' ? 'squads' : new URLSearchParams(location.search).get('fixture') ?? 'squads');
let started = 0;

export function start(_address: string) {
  if (state() === 'limit') throw new ApiError(429, 'limit', 'You have run 10 check-ups today. You can run more after 00:00 UTC. Check-ups you already ran, and shared links, still open.');
  started = Date.now();
  return { id: 'fx' + state(), status: 'working' };
}

const READS = [
  ['reading_address', 'Find the address on Solana', 'Is it a Squads, a Squads treasury or a wallet?'],
  ['reading_balances', 'List what it holds', 'SOL and every token'],
  ['reading_prices', "Get each token's price from CoinGecko", 'Two prices for each token, and where it trades'],
  ['reading_payments', 'Work out the spending', 'What left it in the last 90 days, apart from swaps'],
  ['market_days', 'See what 2 bad market days would do to what it holds', '10 Oct 2025 and 11 Mar 2023']
];
export function view(id: string, sharedLink = false): CheckupView {
  const s = state();
  const reads = (at: number) => READS.map(([step, title, detail], i) => ({ step, title, detail, state: (i < at ? 'done' : i === at ? 'now' : 'later') as 'done' | 'now' | 'later' }));
  const base: CheckupView = {
    id: sharedLink ? '' : id, address: s === 'wallet' ? WA : SQ, kind: s === 'wallet' ? 'wallet' : 'squads', status: 'ready', error: '', step: 'done', step_sentence: '', step_detail: {}, reads: reads(5), waiting: 0,
    report: null, retries: 0, facts_base: '/api/checkups/fx/', created_at: AS_OF, finished_at: AS_OF, mine: !sharedLink, share: s === 'shared' && !sharedLink ? { token: 'fxshared', path: '/r/fxshared', views: 4, made_at: AS_OF } : null, shared: sharedLink
  };
  if (s === 'loading' || s.startsWith('at')) {
    if (!started) started = Date.now();
    const at = s.startsWith('at') ? Number(s.slice(2)) : Math.floor((Date.now() - started) / 1500);
    if (at < 5) return { ...base, status: 'working', step: READS[at][0], step_sentence: at === 2 ? 'Pricing 3 of 4 tokens.' : '', reads: reads(at), finished_at: null };
    return { ...base, report: squads() };
  }
  if (s === 'failed') return { ...base, status: 'could_not_finish', error: 'failed', sentence: 'Solana did not answer at 14:00 UTC. Nothing was saved, and this try does not use up one of your check-ups for today. Try again in a minute.' };
  if (s === 'notfound') return { ...base, status: 'could_not_finish', error: 'notfound', kind: 'wallet', sentence: 'It is not a Squads, and it holds no tokens Mandate has a price for. If you copied it from the Squads app, copy the address under Settings, then paste it again.' };
  return { ...base, report: s === 'wallet' ? wallet() : s === 'partial' ? partial() : s === 'days' ? answered() : squads() };
}

const sol = (label: string, display: string, formula: string, endpoint: string, sec: number, slot: number): Partial<FactFull> => ({ label, display, formula, source: 'solana_rpc', endpoint, fetched_at: `2026-12-03T14:00:${String(sec).padStart(2, '0')}Z`, slot });
const der = (label: string, display: string, formula: string): Partial<FactFull> => ({ label, display, formula, source: 'derived' });
const FACTS: Record<number, Partial<FactFull>> = {
  1: der('Treasury value', '$1,284,300', 'Sum of 4 tokens, each amount x price.'),
  2: sol('Signers who must approve', '2 of 3', "From the Squads account: 2 signatures needed, 3 members who can approve. The agent's key is not counted.", 'Squads account Sqd8…4mNo', 1, 381204417),
  3: sol('Waiting time before money moves', 'None', 'From the Squads account: a waiting time of 0 seconds.', 'Squads account Sqd8…4mNo', 1, 381204417),
  4: der('Signers you could lose', '1', 'Members who can approve, less signatures needed = 3 - 2.'),
  5: sol('Who can change the signers', 'The signers together', 'The Squads account has no settings key of its own, so a change needs 2 of 3 signatures like any payment.', 'Squads account Sqd8…4mNo', 1, 381204417),
  6: sol('Spending limits on the treasury', 'None', 'No spending-limit accounts point at this treasury.', 'Squads spending limits for Sqd8…4mNo', 2, 381204418),
  7: { label: 'What the standard asks', display: 'At least 3 of 5', formula: 'Solana Operational Security Standard, Squads page: $1 million to $10 million needs at least 3 of 5; never 1 of N.', source: 'standard', endpoint: 'publish.obsidian.md/sos/standard/wiki/squads', fetched_at: '2026-12-03T00:00:00Z' },
  8: { label: "Drift's setup", display: '2 of 5, no waiting time', formula: 'As reported by BlockSec after the loss on 1 April 2026.', source: 'report', endpoint: 'blocksec.com/blog/drift-protocol-incident-multisig-governance-compromise-via-durable-nonce-exploitation', fetched_at: '2026-12-03T00:00:00Z' },
  11: { label: 'ORBT value', display: '$667,836', formula: 'amount x price = 16,209,600 x $0.0412', source: 'coingecko', endpoint: '/onchain/simple/networks/solana/token_price/{mint}', fetched_at: '2026-12-03T14:00:04Z' },
  12: der("Biggest token's share", '52.0%', 'ORBT value / treasury value = 667,836 / 1,284,300'),
  13: der('Stablecoins', '$398,133', 'USDC held, at $1.00.'),
  14: der('Price drop from selling 3,790,000 ORBT, the fix', 'about 0.8%', 'Selling 3,790,000 ORBT ($156,148) into $410,000 that can be sold before the price drops 2%.'),
  15: der('Runway', '11.4 months', 'stablecoins / monthly spending = 398,133 / 35,000'),
  16: sol('Monthly spending', '$35,000', 'What left the treasury in the last 90 days, apart from swaps, divided by 3 = 105,000 / 3.', 'Treasury Vau3…t7Hc, transfers out since 4 Sep 2026', 6, 381204431),
  17: { label: 'Fall on 10 October 2025', display: '23.5%', formula: 'Each token moved from its price at 00:00 UTC to its lowest hourly price that day.', source: 'coingecko', endpoint: '/coins/{id}/market_chart/range?from=2025-10-10&to=2025-10-11', fetched_at: '2026-12-03T14:00:09Z' },
  18: { label: 'Fall on 11 March 2023', display: '9.5%', formula: 'Each token moved from its price at 00:00 UTC to its lowest hourly price that day.', source: 'coingecko', endpoint: '/coins/{id}/market_chart/range?from=2023-03-11&to=2023-03-12', fetched_at: '2026-12-03T14:00:10Z' },
  19: der('Worth of the sale', 'about $156,000', '3,790,000 ORBT x $0.0412.')
};
export function fact(id: number): FactFull {
  const f = FACTS[id] ?? der('Figure', '', '');
  return { id, name: '', subject_label: '', value: null, text_value: null, unit: '', as_of: AS_OF, endpoint: null, fetched_at: null, response_hash: null, json_path: null, worked: null, parents: [], recorded: true, slot: null, formula: null, label: '', display: '', source: 'derived', ...f } as FactFull;
}
