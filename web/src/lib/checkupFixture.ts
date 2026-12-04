// Dev only (?fixture=<state> on a check-up page): the designer's sample check-up (prototype data.js, MD.checkup) in
// the core's report shape, so every state can be drawn before the core's routes land. Made-up addresses; never in the
// built app (checkup.ts imports it only under import.meta.env.DEV).
// States: squads (default), wallet, partial, loading (or at0 to at4), failed, notfound, shared, limit.
import type { CheckupView, Figure, Report } from './checkup';
import type { FactFull } from './types';
import { ApiError } from './api';

const F = (value: number, unit: string, ...ids: number[]): Figure => ({ value, unit, display: '', fact_ids: ids });
const SQ = 'Sqd8SampLeSquadsAddressNotReaLxxxxxxxxx4mNo';
const TR = 'Vau3SampLeTreasuryAddressNotReaLxxxxxxt7Hc';
const WA = '9fJwSampLeWaLLetAddressNotReaLxxxxxxxxxr2Td';
const AS_OF = '2026-12-03T14:00:00Z';

const squads = (): Report => ({
  version: 1, address: SQ, address_short: 'Sqd8...4mNo', kind: 'squads', kind_words: 'Squads', multisig: SQ, vault: TR, vault_index: 0,
  sample: true, banner: 'Sample data. This is an example team, as Solana and CoinGecko showed it on 3 December 2026 at 14:00 UTC. Nothing here is live.',
  as_of: AS_OF, as_of_words: '3 December 2026, 14:00 UTC',
  headline: { problems: 2, sentence: '', items: [] },
  setup: {
    grade: {
      grade: 'work', line: '2 of 3 signatures, no time lock', say: 'For a treasury of $1.3 million, the Solana security standard asks for at least 3 of 5.',
      drift: 'Two signatures and no time lock is how Drift was set up when it lost about $285 million on 1 April 2026.',
      rows: [
        { key: 'threshold', what: 'Signatures needed', here: '2 of 3', standard: 'At least 3 of 5 for $1 million to $10 million; never 1 of N', grade: 'work', formula: 'Read from the Squads account: threshold 2, members who can approve 3.' },
        { key: 'spare', what: 'Spare signers', here: '1', standard: 'More than 1, so one lost key cannot lock the treasury', grade: 'work', formula: 'Members who can approve, less signatures needed = 3 - 2.' },
        { key: 'timelock', what: 'Time lock', here: 'None', standard: 'Up to 24 hours under $10 million; 24 to 48 hours above', grade: 'good', formula: 'Read from the Squads account: time lock 0 seconds.' },
        { key: 'config', what: 'Who can change the signers', here: 'The signers together', standard: 'The same signatures as any payment', grade: 'good', formula: 'The Squads account has no settings key of its own, so a change needs 2 of 3 signatures like any payment.' },
        { key: 'limits', what: 'Spending limits on the treasury', here: 'None', standard: 'None on the main treasury', grade: 'good', formula: 'No spending-limit accounts point at this treasury.' },
        { key: 'people', what: 'Each signer a different person, with a hardware wallet', here: 'Not shown on Solana', standard: 'Ask your signers', grade: 'unknown', formula: '' }
      ],
      change: ['Add 2 signers in Squads, so there are 5.', 'Then, as a separate change, require 3 signatures.', 'Think about a time lock of up to 24 hours, with a way to cancel during it.'],
      needs_work: 2, tier: { name: '$1 million to $10 million', min_threshold: 3, min_signers: 5, min_time_lock_hours: 0, max_time_lock_hours: 24 },
      value_known: true, source: 'Solana Operational Security Standard', source_url: 'https://publish.obsidian.md/sos/standard/wiki/squads'
    },
    summary: '', threshold: F(2, 'count', 2), signers: F(3, 'count', 2), members: F(3, 'count', 2), time_lock: F(0, 'seconds', 3), config_authority: null
  },
  money: {
    prices_known: true, sentence: '', total: F(1284300, 'usd', 1),
    holdings: [
      { mint: 'm1', symbol: 'ORBT', name: 'Orbit', stable: false, amount: F(16209600, 'tokens', 10), price_pools: null, price_market: null, price: null, value: F(667836, 'usd', 11), share: F(0.52, 'share', 12), flag: '', days_to_sell: F(2.4, 'days') },
      { mint: 'm2', symbol: 'USDC', name: 'USD Coin', stable: true, amount: F(398133, 'tokens'), price_pools: null, price_market: null, price: null, value: F(398133, 'usd'), share: F(0.31, 'share'), flag: '', days_to_sell: F(0.1, 'days') },
      { mint: 'm3', symbol: 'SOL', name: 'Solana', stable: false, amount: F(1021, 'tokens'), price_pools: null, price_market: null, price: null, value: F(182371, 'usd'), share: F(0.142, 'share'), flag: '', days_to_sell: F(0.1, 'days') },
      { mint: 'm4', symbol: 'LUMA', name: 'Luma', stable: false, amount: F(899000, 'tokens'), price_pools: null, price_market: null, price: null, value: F(35960, 'usd'), share: F(0.028, 'share'), flag: 'one_price', flag_sentence: 'One price only. No trading data since 12:00', days_to_sell: null }
    ],
    largest: { symbol: 'ORBT', mint: 'm1', share: F(0.52, 'share', 12), limit: F(0.4, 'share'), above: true, sentence: '' },
    stablecoins: { share: F(0.31, 'share'), value: F(398133, 'usd', 13), limit: F(0.3, 'share'), below: false, sentence: '' },
    exit: { symbol: 'ORBT', mint: 'm1', sell_amount: F(4052400, 'tokens'), sell_value: F(167000, 'usd'), price_move: F(1.5, 'percent', 14), pool_depth: F(410000, 'usd'), pool: 'p', known: true, sentence: '' },
    unpriced: [], not_read: null, notes: [], limits: { largest_share: 0.4, stable_share: 0.3, runway_months: 9 }
  },
  runway: { known: true, months: F(11.4, 'months', 15), monthly_spend: F(35000, 'usd', 16), stablecoins: F(398133, 'usd', 13), minimum: F(9, 'months'), below: false, spend_from: 'estimated', payments: 21, transactions_read: 140, days: 90, sentence: '', spend_sentence: '' },
  replays: [
    { id: 'd1010', date: '10 October 2025', name: 'The October sell-off', what: 'The largest day of forced selling in crypto on record.', known: true, lost: F(301800, 'usd', 17), fall: F(23.5, 'percent', 17), runway_before: F(11.4, 'months'), runway_after: F(11.4, 'months'),
      moves: [{ symbol: 'ORBT', move: F(-41.2, 'percent') }, { symbol: 'SOL', move: F(-14.6, 'percent') }, { symbol: 'USDC', move: F(0, 'percent') }, { symbol: 'LUMA', move: null }],
      says: 'The treasury would have lost about $302,000 in a day, 24% of it. Runway would not change: it is in USDC.', fix_saves: F(64200, 'usd'), fix_line: 'With the fix, it would have lost about $64,200 less.', note: 'LUMA had no price that day, so it keeps its price at the check-up.' },
    { id: 'd0311', date: '11 March 2023', name: 'USDC slips to $0.88', what: "A bank holding USDC's reserves failed. USDC fell 12.3% before it recovered.", known: true, lost: F(121900, 'usd', 18), fall: F(9.5, 'percent', 18), runway_before: F(11.4, 'months'), runway_after: F(10.0, 'months'),
      moves: [{ symbol: 'ORBT', move: F(-9.6, 'percent') }, { symbol: 'SOL', move: F(-4.8, 'percent') }, { symbol: 'USDC', move: F(-12.3, 'percent') }, { symbol: 'LUMA', move: null }],
      says: 'The treasury would have lost about $122,000, 9.5% of it, and runway would have dropped to 10.0 months for a day.', fix_saves: F(-3900, 'usd'), fix_line: 'The fix would not help here: it moves money into USDC, the token that fell.', note: 'LUMA had no price that day, so it keeps its price at the check-up.' }
  ],
  sources: [],
  fix: { sell_amount: 3790000, sell_symbol: 'ORBT', min_received: 153960, buy_symbol: 'USDC', worth: F(156000, 'usd', 19), share_now: F(0.52, 'share', 12), share_after: F(0.399, 'share'), limit: F(0.4, 'share'), checks: 4 }
});

const wallet = (): Report => {
  const r = squads();
  return {
    ...r, address: WA, address_short: '9fJw...r2Td', kind: 'wallet', kind_words: 'Wallet', multisig: null, vault: WA, vault_index: null, setup: null,
    banner: 'Sample data. This is a made-up wallet, as Solana and CoinGecko showed it on 3 December 2026 at 14:00 UTC. Nothing here is live.',
    money: {
      ...r.money, total: F(48200, 'usd'),
      holdings: [
        { mint: 's', symbol: 'SOL', name: 'Solana', stable: false, amount: F(167, 'tokens'), price_pools: null, price_market: null, price: null, value: F(29884, 'usd'), share: F(0.62, 'share'), flag: '', days_to_sell: F(0.1, 'days') },
        { mint: 'j', symbol: 'JUP', name: 'Jupiter', stable: false, amount: F(19800, 'tokens'), price_pools: null, price_market: null, price: null, value: F(10122, 'usd'), share: F(0.21, 'share'), flag: '', days_to_sell: F(0.1, 'days') },
        { mint: 'u', symbol: 'USDC', name: 'USD Coin', stable: true, amount: F(8194, 'tokens'), price_pools: null, price_market: null, price: null, value: F(8194, 'usd'), share: F(0.17, 'share'), flag: '', days_to_sell: F(0.1, 'days') }
      ],
      largest: { symbol: 'SOL', mint: 's', share: F(0.62, 'share'), limit: F(0.4, 'share'), above: true, sentence: '' },
      stablecoins: { share: F(0.17, 'share'), value: F(8194, 'usd'), limit: F(0.3, 'share'), below: true, sentence: '' },
      exit: null
    },
    runway: { ...r.runway, months: F(4.3, 'months'), monthly_spend: F(1900, 'usd'), stablecoins: F(8194, 'usd'), below: true },
    replays: [
      { ...r.replays[0], lost: F(7400, 'usd'), runway_before: F(4.3, 'months'), runway_after: F(4.3, 'months'), moves: [{ symbol: 'SOL', move: F(-14.6, 'percent') }, { symbol: 'JUP', move: F(-30.4, 'percent') }, { symbol: 'USDC', move: F(0, 'percent') }], says: 'This wallet would have lost about $7,400 in a day, 15% of it.', fix_saves: null, fix_line: '', note: '' },
      { ...r.replays[1], lost: F(2500, 'usd'), runway_before: F(4.3, 'months'), runway_after: F(3.8, 'months'), moves: [{ symbol: 'SOL', move: F(-4.8, 'percent') }, { symbol: 'USDC', move: F(-12.3, 'percent') }, { symbol: 'JUP', move: null }], says: 'This wallet would have lost about $2,500, 5.1% of it, and runway would have dropped to 3.8 months.', fix_saves: null, fix_line: '', note: 'JUP had no price that day, so it keeps its price at the check-up.' }
    ],
    fix: { sell_amount: 59, sell_symbol: 'SOL', min_received: 10420, buy_symbol: 'USDC', worth: F(10500, 'usd'), share_now: F(0.62, 'share'), share_after: F(0.4, 'share'), limit: F(0.4, 'share'), checks: 4 }
  };
};

const partial = (): Report => {
  const r = squads();
  const h = r.money.holdings;
  h[0] = { ...h[0], share: F(0.535, 'share', 12) };
  h[1] = { ...h[1], share: F(0.319, 'share') };
  h[2] = { ...h[2], share: F(0.146, 'share') };
  h[3] = { ...h[3], value: null, share: null, flag: 'unpriced', flag_sentence: 'No price from CoinGecko. Left out of the total', days_to_sell: null };
  r.money.total = F(1248340, 'usd', 1);
  r.money.unpriced = ['LUMA'];
  r.money.largest = { ...r.money.largest!, share: F(0.535, 'share', 12) };
  r.money.exit = { ...r.money.exit!, known: false, price_move: null };
  r.replays[1] = { ...r.replays[1], known: false, lost: null };
  return r;
};

const state = () => (typeof location === 'undefined' ? 'squads' : new URLSearchParams(location.search).get('fixture') ?? 'squads');
let started = 0;

export function start(_address: string) {
  if (state() === 'limit') throw new ApiError(429, 'checkup_limit', 'You have started 10 check-ups in the last hour. You can start another after 15:04 UTC. The check-ups you started still open from their links.');
  started = Date.now();
  return { id: 'fx' + state(), status: 'working' };
}

export function view(id: string): CheckupView {
  const s = state();
  const base: CheckupView = {
    id, address: s === 'wallet' ? WA : SQ, kind: s === 'wallet' ? 'wallet' : 'squads', status: 'ready', step: 'done', step_sentence: '', step_detail: {}, steps: [], waiting: 0,
    report: null, created_at: AS_OF, finished_at: AS_OF
  };
  if (s === 'loading' || s.startsWith('at')) {
    if (!started) started = Date.now();
    const at = s.startsWith('at') ? Number(s.slice(2)) : Math.floor((Date.now() - started) / 1500);
    const steps = ['reading_address', 'reading_balances', 'reading_prices', 'reading_payments', 'writing'];
    if (at < 5) return { ...base, status: 'working', step: steps[at], step_sentence: at === 2 ? 'Pricing 3 of 4 tokens.' : '', finished_at: null };
    return { ...base, report: squads() };
  }
  if (s === 'failed') return { ...base, status: 'could_not_finish', sentence: 'Solana did not answer at 14:00 UTC. Nothing was saved, and this did not count against your check-ups for the day. Try again in a minute.' };
  if (s === 'notfound') return { ...base, kind: 'wallet', report: { ...wallet(), money: { ...wallet().money, holdings: [], largest: null, total: null } } };
  if (s === 'shared') return { ...base, report: squads(), share: { token: id, views: 4, made_at: AS_OF } };
  return { ...base, report: s === 'wallet' ? wallet() : s === 'partial' ? partial() : squads() };
}

const sol = (label: string, display: string, formula: string, endpoint: string, sec: number, slot: number): Partial<FactFull> => ({ label, display, formula, source: 'solana_rpc', endpoint, fetched_at: `2026-12-03T14:00:${String(sec).padStart(2, '0')}Z`, slot });
const der = (label: string, display: string, formula: string): Partial<FactFull> => ({ label, display, formula, source: 'derived' });
const FACTS: Record<number, Partial<FactFull>> = {
  1: der('Treasury value', '$1,284,300', 'Sum of 4 tokens, each amount x price.'),
  2: sol('Signatures needed', '2 of 3', "Read from the Squads account: threshold 2, members 3. The agent's key is not counted.", 'Squads account Sqd8...4mNo', 1, 381204417),
  3: sol('Time lock', 'None', 'Read from the Squads account: time lock 0 seconds.', 'Squads account Sqd8...4mNo', 1, 381204417),
  11: { label: 'ORBT value', display: '$667,836', formula: 'amount x price = 16,209,600 x $0.0412', source: 'coingecko', endpoint: '/onchain/simple/networks/solana/token_price/{mint}', fetched_at: '2026-12-03T14:00:04Z' },
  12: der("Biggest token's share", '52.0%', 'ORBT value / treasury value = 667,836 / 1,284,300'),
  13: der('Stablecoins', '$398,133', 'USDC held, at $1.00.'),
  14: der('Price move from selling a quarter of the ORBT', 'about 1.5%', 'Selling 4,052,400 ORBT (about $167,000) against $410,000 of pool depth within 2%.'),
  15: der('Runway', '11.4 months', 'stablecoins / monthly spending = 398,133 / 35,000'),
  16: sol('Monthly spending', '$35,000', 'What left the treasury in the last 90 days, apart from swaps, divided by 3 = 105,000 / 3.', 'Treasury Vau3...t7Hc, transfers out since 4 Sep 2026', 6, 381204431),
  17: { label: 'Fall on 10 October 2025', display: '23.5%', formula: 'Each token moved from its price at 00:00 UTC to its lowest hourly price that day: ORBT -41.2%, SOL -14.6%, USDC 0%.', source: 'coingecko', endpoint: '/coins/{id}/market_chart/range?from=2025-10-10&to=2025-10-11', fetched_at: '2026-12-03T14:00:09Z' },
  18: { label: 'Fall on 11 March 2023', display: '9.5%', formula: 'Each token moved from its price at 00:00 UTC to its lowest hourly price that day: ORBT -9.6%, SOL -4.8%, USDC -12.3%.', source: 'coingecko', endpoint: '/coins/{id}/market_chart/range?from=2023-03-11&to=2023-03-12', fetched_at: '2026-12-03T14:00:10Z' },
  19: der('Worth of the sale', 'about $156,000', '3,790,000 ORBT x $0.0412.')
};
export function fact(id: number): FactFull {
  const f = FACTS[id] ?? der('Figure', '', '');
  return { id, name: '', subject_label: '', value: null, text_value: null, unit: '', as_of: AS_OF, endpoint: null, fetched_at: null, response_hash: null, json_path: null, worked: null, parents: [], recorded: true, slot: null, formula: null, label: '', display: '', source: 'derived', ...f } as FactFull;
}
