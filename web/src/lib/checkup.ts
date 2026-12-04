// The public check-up (S15): types for the core's report (core/internal/checkup/report.go, setup.Grade in
// core/internal/setup/setup.go) and the client for its routes. Public, no sign-in. The check-up's id is its link.
// Fields the core does not give yet are optional here (fix, replays, days to sell, share); the page leaves out what
// is missing instead of guessing.
import { api, send, ApiError } from '$lib/api';
import type { FactFull } from '$lib/types';
import { usd, pct, tokens, num } from '$lib/format';

export type Figure = { value: number | null; unit: string; display: string; fact_ids: number[] };

export type SetupRow = { key: string; what: string; here: string; standard: string; grade: 'good' | 'work' | 'unknown'; formula: string };
export type SetupGrade = {
  grade: 'good' | 'work';
  line: string;
  say: string;
  drift?: string;
  rows: SetupRow[];
  change: string[];
  needs_work: number;
  tier: { name: string; min_threshold: number; min_signers: number; min_time_lock_hours: number; max_time_lock_hours: number };
  value_known: boolean;
  source: string;
  source_url: string;
};
export type Setup = { grade: SetupGrade; summary: string; threshold: Figure; signers: Figure; members: Figure; time_lock: Figure; config_authority: string | null };

export type Holding = {
  mint: string;
  symbol: string;
  name: string;
  stable: boolean;
  amount: Figure;
  price_pools: Figure | null;
  price_market: Figure | null;
  price: Figure | null;
  value: Figure | null;
  share: Figure | null;
  flag: string;
  flag_sentence?: string;
  /** Days to sell all of it at a tenth of a day's trading (not in the core yet). */
  days_to_sell?: Figure | null;
};
export type Money = {
  prices_known: boolean;
  sentence: string;
  total: Figure | null;
  holdings: Holding[];
  largest: { symbol: string; mint: string; share: Figure | null; limit: Figure | null; above: boolean; sentence: string } | null;
  stablecoins: { share: Figure | null; value: Figure | null; limit: Figure | null; below: boolean; sentence: string } | null;
  exit: { symbol: string; mint: string; sell_amount: Figure | null; sell_value: Figure | null; price_move: Figure | null; pool_depth: Figure | null; pool: string; known: boolean; sentence: string } | null;
  unpriced: string[];
  not_read: { tokens: number; sentence: string } | null;
  notes: string[];
  limits: { largest_share: number; stable_share: number; runway_months: number };
};
export type Runway = {
  known: boolean;
  months: Figure | null;
  monthly_spend: Figure | null;
  stablecoins: Figure | null;
  minimum: Figure | null;
  below: boolean;
  spend_from: 'estimated' | 'given' | 'team' | 'none' | string;
  payments: number;
  transactions_read: number;
  days: number;
  sentence: string;
  spend_sentence: string;
};
/** A named market day run on the holdings at the check-up (not in the core yet: replays is always empty). */
export type Replay = {
  id: string;
  date: string;
  name: string;
  what: string;
  known: boolean;
  sentence?: string;
  lost: Figure | null;
  fall: Figure | null;
  runway_before: Figure | null;
  runway_after: Figure | null;
  moves: { symbol: string; move: Figure | null }[];
  says: string;
  fix_saves: Figure | null;
  fix_line: string;
  note: string;
};
/** The fix the check-up sized (not in the core yet). */
export type CheckupFix = {
  sell_amount: number;
  sell_symbol: string;
  min_received: number;
  buy_symbol: string;
  worth: Figure;
  share_now: Figure;
  share_after: Figure;
  limit: Figure;
  checks: number;
};
export type Report = {
  version: number;
  address: string;
  address_short: string;
  kind: 'squads' | 'squads_vault' | 'wallet';
  kind_words: string;
  multisig: string | null;
  vault: string;
  vault_index: number | null;
  name?: string;
  sample: boolean;
  banner: string | null;
  as_of: string;
  as_of_words: string;
  headline: { problems: number; sentence: string; items: { key: string; part: string; words: string; fact_ids: number[] }[] };
  setup: Setup | null;
  money: Money;
  runway: Runway;
  replays: Replay[];
  sources: string[];
  fix?: CheckupFix | null;
};

export type Step = 'waiting' | 'reading_address' | 'reading_balances' | 'reading_prices' | 'reading_payments' | 'writing' | 'done' | string;
export type CheckupView = {
  id: string;
  address: string;
  kind: string;
  status: 'working' | 'ready' | 'could_not_finish';
  step: Step;
  step_sentence: string;
  step_detail: Record<string, unknown>;
  steps: { key: string; sentence: string }[];
  waiting: number;
  sentence?: string;
  report: Report | null;
  created_at: string;
  finished_at: string | null;
  /** The share link, for the maker only (not in the core yet). */
  share?: { token: string; views: number; made_at: string } | null;
};

// ---- the client ----
// The maker of a check-up keeps the secret the core hands back, in this browser only: it lets them see the views
// of a shared link and stop sharing it.
const makerKey = (id: string) => `m-checkup-maker:${id}`;
export function makerSecret(id: string): string | null {
  try {
    return localStorage.getItem(makerKey(id));
  } catch {
    return null;
  }
}
function keepMaker(id: string, secret: string | undefined) {
  if (!secret) return;
  try {
    localStorage.setItem(makerKey(id), secret);
  } catch {
    /* private mode: the link still works, without the maker's view */
  }
}
const makerHeaders = (id: string): HeadersInit => {
  const s = makerSecret(id);
  return s ? { 'X-Checkup-Maker': s } : {};
};

// Dev only: ?fixture=1 on any check-up page reads the prototype's sample (lib/checkupFixture.ts) instead of the core,
// so every state can be drawn before the core's routes land. Not in the built app.
const fixture = async () => (import.meta.env.DEV && typeof location !== 'undefined' && new URLSearchParams(location.search).get('fixture') ? await import('./checkupFixture') : null);

export async function startCheckup(address: string, monthlySpend?: number): Promise<{ id: string; status: string; reused?: boolean }> {
  const fx = await fixture();
  if (fx) return fx.start(address);
  const r = await api<{ id: string; status: string; reused?: boolean; maker?: string; maker_secret?: string }>('/api/checkups', send('POST', { address, monthly_spend: monthlySpend }));
  keepMaker(r.id, r.maker_secret ?? r.maker);
  return r;
}
export async function getCheckup(id: string): Promise<CheckupView> {
  const fx = await fixture();
  if (fx) return fx.view(id);
  return api<CheckupView>(`/api/checkups/${encodeURIComponent(id)}`, { headers: makerHeaders(id) });
}
/** Runs one part again (part: money, days). Where the core has no such route yet, the whole check-up starts again. */
export async function retryPart(cu: CheckupView, part: string): Promise<{ id: string }> {
  try {
    await api(`/api/checkups/${encodeURIComponent(cu.id)}/retry?part=${encodeURIComponent(part)}`, { method: 'POST', headers: makerHeaders(cu.id) });
    return { id: cu.id };
  } catch (e) {
    if (e instanceof ApiError && (e.status === 404 || e.status === 405) && !e.code) return startCheckup(cu.address);
    throw e;
  }
}
/** Makes (or reads) the share link. Until the core has share links, the check-up's own id is its link. */
export async function share(id: string): Promise<{ token: string; views: number | null; canStop: boolean }> {
  try {
    const r = await api<{ token: string; views: number }>(`/api/checkups/${encodeURIComponent(id)}/share`, { method: 'POST', headers: makerHeaders(id) });
    return { token: r.token, views: r.views ?? 0, canStop: true };
  } catch (e) {
    if (e instanceof ApiError && (e.status === 404 || e.status === 405) && !e.code) return { token: id, views: null, canStop: false };
    throw e;
  }
}
export async function stopSharing(id: string) {
  await api(`/api/checkups/${encodeURIComponent(id)}/share`, { method: 'DELETE', headers: makerHeaders(id) });
}
/** A shared check-up, as anyone with its link sees it. */
export async function getShared(token: string): Promise<CheckupView> {
  const fx = await fixture();
  if (fx) return fx.view(token);
  try {
    return await api<CheckupView>(`/api/shares/${encodeURIComponent(token)}`);
  } catch (e) {
    // until the core serves share links, a token is the check-up's id
    if (e instanceof ApiError && e.status === 404 && !e.code) return api<CheckupView>(`/api/checkups/${encodeURIComponent(token)}`);
    throw e;
  }
}
/** The facts behind a figure are read from the check-up's own scope. */
export const factsBase = (id: string) => `/api/checkups/${encodeURIComponent(id)}/`;
export async function getFact(base: string, id: number): Promise<FactFull> {
  const fx = await fixture();
  if (fx) return fx.fact(id);
  return api<FactFull>(`${base}facts/${id}`);
}

/** The sample Squads and sample wallet addresses, from /api/mode's sample block. */
export function sampleAddresses(mode: unknown): { squads: string | null; wallet: string | null } {
  const s = ((mode as { sample?: Record<string, unknown> } | null)?.sample ?? {}) as Record<string, unknown>;
  const pick = (...k: string[]) => k.map((x) => s[x]).find((v): v is string => typeof v === 'string' && v.length >= 32) ?? null;
  return { squads: pick('checkup_squads', 'squads', 'multisig', 'address'), wallet: pick('checkup_wallet', 'wallet') };
}

// ---- reading a report ----
/** The figure's first fact, the one its dotted underline opens. */
export const fid = (f: Figure | null | undefined) => f?.fact_ids?.[0] ?? null;
/** A figure printed by format.ts in PRODUCT-VOICE's precision. */
export function fv(f: Figure | null | undefined): string {
  if (!f || f.value == null) return '';
  const v = f.value;
  switch (f.unit) {
    case 'usd':
      return usd(v);
    case 'share':
      return pct(v, 1);
    case 'percent':
      return pct(v / 100, 1);
    case 'months':
      return `${v.toFixed(1)} ${v === 1 ? 'month' : 'months'}`;
    case 'days':
      return `${v.toFixed(1)} ${v === 1 ? 'day' : 'days'}`;
    case 'tokens':
      return tokens(v);
    case 'count':
      return num(v);
  }
  return f.display;
}
/** An estimate: "about 1.5%", "about $156,000" (three significant figures). */
export function about(f: Figure | null | undefined): string {
  if (!f || f.value == null) return '';
  if (f.unit === 'usd') {
    const v = f.value, p = Math.pow(10, Math.max(0, Math.floor(Math.log10(Math.abs(v) || 1)) - 2));
    return 'about ' + usd(Math.round(v / p) * p);
  }
  return 'about ' + fv(f);
}

export type GradeKey = 'work' | 'good' | 'unknown' | 'none' | 'days' | 'notyet';
export type Part = { id: 'signing' | 'money' | 'runway' | 'days'; name: string; g: GradeKey; line: string; say: string; sayHome?: string };

/** The two named market days. Their dates and names are fixed; the losses come from the core. */
export const MARKET_DAYS = [
  { id: 'd1010', date: '10 October 2025', name: 'The October sell-off', what: 'The largest day of forced selling in crypto on record.' },
  { id: 'd0311', date: '11 March 2023', name: 'USDC slips to $0.88', what: "A bank holding USDC's reserves failed. USDC fell 12.3% before it recovered." }
];

export const isWallet = (r: Report) => r.kind === 'wallet';
/** Partly checked: a token could not be priced, the price move could not be read, or a market day was not answered. */
export const isPartial = (r: Report) => r.money.unpriced.length > 0 || !r.money.prices_known || (!!r.money.exit && !r.money.exit.known) || r.replays.some((d) => !d.known);
/** Nothing to check: not a Squads, and nothing Mandate can price. */
export const isEmpty = (r: Report) => r.kind === 'wallet' && r.money.holdings.length === 0;

export function parts(r: Report): Part[] {
  const wallet = isWallet(r), m = r.money, holder = wallet ? 'wallet' : 'treasury';
  const out: Part[] = [];
  // 1. signing
  if (wallet || !r.setup) {
    out.push({ id: 'signing', name: 'Signing setup', g: 'none', line: 'One key signs alone', say: 'A plain wallet has one key. Mandate grades signing only for a Squads.' });
  } else {
    const s = r.setup.grade, t = s.tier;
    const say = r.setup.threshold.value != null && r.setup.threshold.value <= 1 ? s.say : `The standard asks for at least ${t.min_threshold} of ${t.min_signers} at this size.`;
    out.push({ id: 'signing', name: 'Signing setup', g: s.grade, line: s.line + (s.drift ? '. Like Drift' : ''), say, sayHome: s.say });
  }
  // 2. money
  const lg = m.largest, partialMoney = m.unpriced.length > 0 || !m.prices_known;
  const exitKnown = !!m.exit?.known && m.exit.price_move?.value != null;
  let mg: GradeKey = lg?.above ? 'work' : 'good';
  if (!m.prices_known || !lg) mg = 'unknown';
  else if (partialMoney || (m.exit && !m.exit.known)) mg = 'unknown';
  const limit = pct(m.limits.largest_share, 0);
  const line = !lg || !m.prices_known ? 'Prices could not be read' : partialMoney ? `${fv(lg.share)} of what was priced is in ${lg.symbol}` : `${fv(lg.share)} is in one token, ${lg.symbol}`;
  let say: string, sayHome: string;
  if (!m.prices_known) say = sayHome = 'CoinGecko did not answer, so the tokens have amounts but no values.';
  else if (partialMoney || (m.exit && !m.exit.known)) {
    const bits = [];
    if (m.unpriced.length) bits.push(`${joinAnd(m.unpriced)} could not be priced.`);
    if (m.exit && !m.exit.known && lg) bits.push(`How far a sale would move the ${lg.symbol} price could not be checked.`);
    say = sayHome = bits.join(' ');
  } else {
    const move = exitKnown ? `Selling a quarter would move its price ${about(m.exit!.price_move)}.` : '';
    say = [`Mandate suggests no token above ${limit}.`, move].filter(Boolean).join(' ');
    sayHome = move || `Mandate suggests no token above ${limit}.`;
  }
  out.push({ id: 'money', name: 'Money', g: mg, line, say, sayHome });
  // 3. runway
  const rw = r.runway;
  if (rw.known && rw.months) {
    const at = rw.monthly_spend ? `At ${fv(rw.monthly_spend)} a month` : '';
    const say3 = wallet
      ? `${at}. Mandate suggests at least ${m.limits.runway_months} months.`
      : `${at}, what left the ${holder} over the last ${rw.days || 90} days.`;
    out.push({ id: 'runway', name: 'Runway', g: rw.below ? 'work' : 'good', line: `Stablecoins cover ${fv(rw.months)}`, say: say3 });
  } else {
    out.push({ id: 'runway', name: 'Runway', g: 'unknown', line: 'Runway is not known', say: rw.sentence });
  }
  // 4. market days
  const days = r.replays ?? [];
  if (!days.length) {
    out.push({ id: 'days', name: 'If this day happened again', g: 'notyet', line: 'Not checked yet', say: `10 October 2025 and 11 March 2023 are not part of this check-up yet.` });
  } else {
    const a = days[0], b = days[1];
    const off = days.find((d) => !d.known);
    const first = a.known ? `Lost ${about(a.lost)} on ${a.date}` : `${a.date} could not be run`;
    let s4 = '';
    if (off) s4 = `One of the two days could not be run: CoinGecko did not answer for ${off.date}.`;
    else if (b) s4 = `And ${about(b.lost)} on ${b.date}.` + (a.fix_saves?.value && a.fix_saves.value > 0 ? ` The fix would cut the first loss by ${about(a.fix_saves)}.` : '');
    const home = a.fix_saves?.value && a.fix_saves.value > 0 ? `The fix would cut that loss by ${about(a.fix_saves)}.` : s4;
    out.push({ id: 'days', name: 'If this day happened again', g: off ? 'unknown' : 'days', line: first, say: s4, sayHome: home });
  }
  return out;
}

const NUM = ['No', 'One', 'Two', 'Three', 'Four'];
const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);
export function joinAnd(xs: string[]) {
  return xs.length < 2 ? (xs[0] ?? '') : xs.slice(0, -1).join(', ') + ' and ' + xs[xs.length - 1];
}
/** The verdict: "This Squads: two things need work. A fix is ready for one." Never a team's name. */
export function verdict(r: Report, ps: Part[]): { line: string; sub: string } {
  const who = isWallet(r) ? 'This wallet' : 'This Squads';
  const work = ps.filter((p) => p.g === 'work'), unknown = ps.filter((p) => p.g === 'unknown'), good = ps.filter((p) => p.g === 'good');
  const k = work.length, u = unknown.length;
  const things = k === 0 ? 'nothing needs work' : k === 1 ? 'one thing needs work' : `${lower(NUM[k] ?? String(k))} things need work`;
  let line = `${who}: ${things}${u ? `, ${lower(NUM[u] ?? String(u))} could not be fully checked` : ''}.`;
  if (r.fix) line += ' A fix is ready for one.';
  const name = (p: Part) => (p.id === 'signing' ? 'signing' : p.id === 'days' ? 'one market day' : p.id);
  const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
  const bits: string[] = [];
  if (k) bits.push(`${cap(joinAnd(work.map(name)))} ${k === 1 ? 'needs' : 'need'} work.`);
  if (u) bits.push(`${cap(joinAnd(unknown.map(name)))} could not be fully checked.`);
  else if (good.length) bits.push(`${cap(joinAnd(good.map(name)))} ${good.length === 1 ? 'is' : 'are'} good.`);
  if (isWallet(r)) bits.push('Signing is graded only for a Squads.');
  bits.push('Every figure opens where it came from.');
  return { line, sub: bits.join(' ') };
}

/** The five reads, in order, as the loading state lists them, and which one a step is on. */
export const READS: [string, string][] = [
  ['Read the Squads from Solana', 'Signers, signatures needed, time lock'],
  ['Read what the treasury holds', 'Every token it holds'],
  ['Price each token with CoinGecko', '2 prices for each token'],
  ['Work out the spending', 'What left the treasury in the last 90 days'],
  ['Put the holdings through 2 market days', '10 Oct 2025 and 11 Mar 2023']
];
export function readsDone(step: Step): number {
  return { waiting: 0, reading_address: 0, reading_balances: 1, reading_prices: 2, reading_payments: 3, writing: 4, done: 5 }[step] ?? 0;
}

/** Dev only: a link keeps ?fixture= so the drawn states follow it. In the built app it returns href as is. */
export function keep(href: string): string {
  if (!import.meta.env.DEV || typeof location === 'undefined') return href;
  const f = new URLSearchParams(location.search).get('fixture');
  if (!f) return href;
  const [p, h] = href.split('#');
  return p + (p.includes('?') ? '&' : '?') + 'fixture=' + encodeURIComponent(f) + (h ? '#' + h : '');
}
/** A Solana address as the front door checks it before sending: 32 to 44 letters and numbers, no 0, O, I or l. */
export const looksLikeAddress = (v: string) => /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(v);
/** Reads a check-up until it is ready or could not finish, calling on() with each view. Returns a stop function. */
export function follow(id: string, on: (v: CheckupView) => void, onError: (e: unknown) => void, read: (id: string) => Promise<CheckupView> = getCheckup): () => void {
  let stopped = false, timer: ReturnType<typeof setTimeout> | undefined;
  const tick = async () => {
    try {
      const v = await read(id);
      if (stopped) return;
      on(v);
      if (v.status === 'working') timer = setTimeout(tick, v.step === 'waiting' ? 3000 : 1200);
    } catch (e) {
      if (!stopped) onError(e);
    }
  };
  tick();
  return () => {
    stopped = true;
    clearTimeout(timer);
  };
}
