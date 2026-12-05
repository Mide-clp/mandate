// The public check-up (S15): types for the core's report (core/internal/checkup/report.go, the signing grade from
// core/internal/setup/setup.go) and the client for its routes (core/internal/api/checkups.go). Public, no sign-in.
// The verdict, the four lines and the part grades are the core's words; the page prints each figure through
// format.ts and opens it where it came from ({facts_base}facts/{id}).
import { api, send, ApiError } from '$lib/api';
import type { FactFull } from '$lib/types';
import { usd, pct, tokens, num } from '$lib/format';

export type Figure = { value: number | null; unit: string; display: string; fact_ids?: number[] };
export type Grade = 'good' | 'work' | 'unknown' | 'none' | 'not_checked';

export type SetupRow = { key: string; what: string; here: string; standard: string; grade: 'good' | 'work' | 'unknown'; formula: string };
export type Signing = {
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
  /** The facts behind each row (threshold, spare, timelock, config, limits), the standard (std) and Like Drift (drift). */
  facts: Record<string, number[]>;
  config_authority: string | null;
  retry: boolean;
};
export type Holding = {
  mint: string;
  symbol: string;
  name: string;
  stable: boolean;
  amount: Figure | null;
  price_pools: Figure | null;
  price_market: Figure | null;
  price: Figure | null;
  value: Figure | null;
  share: Figure | null;
  days_to_sell: Figure | null;
  note: string;
  flag: string;
};
export type Money = {
  grade: Grade;
  prices_known: boolean;
  partial: boolean;
  line: string;
  say: string;
  total: Figure | null;
  total_words: string;
  holdings: Holding[];
  largest: { symbol: string; mint: string; share: Figure | null; limit: Figure | null; above: boolean } | null;
  stablecoins: Figure | null;
  exit: { symbol: string; mint: string; sell_amount: Figure | null; sell_value: Figure | null; price_move: Figure | null; pool_depth: Figure | null; pool: string; sentence: string } | null;
  unpriced: string[];
  not_read: { tokens: number; sentence: string } | null;
  could_not_check: string[];
  limit: Figure | null;
};
export type Runway = {
  grade: Grade;
  known: boolean;
  line: string;
  say: string;
  months: Figure | null;
  monthly_spend: Figure | null;
  stablecoins: Figure | null;
  minimum: Figure | null;
  scale_months: number;
  spend_from: 'estimated' | 'given' | 'team' | 'none' | string;
  payments: number;
  transactions_read: number;
  days: number;
  left_out: string[];
  note: string;
  retry: boolean;
};
/** A named market day. The core says Not checked yet until the market days are read; the loss and moves are optional
 *  here until it gives them. */
export type MarketDay = {
  id: string;
  date: string;
  name: string;
  what: string;
  grade: Grade | 'days';
  grade_words: string;
  sentence: string;
  /** The percent lost, the value after the day and the dollars lost; each opens its working. */
  fall?: Figure | null;
  after?: Figure | null;
  lost?: Figure | null;
  worst?: string;
  says?: string;
  moves?: { symbol: string; move: Figure | null }[];
  runway_before?: Figure | null;
  runway_after?: Figure | null;
  fix_saves?: Figure | null;
  fix_line?: string;
  note?: string;
};
export type Fix = {
  /** ready (a Squads), yourself (a plain wallet), none (no sale would help) or not_needed. */
  status: 'ready' | 'yourself' | 'none' | 'not_needed' | string;
  status_words: string;
  title: string;
  sentence: string;
  fixes: Figure | null;
  sell_symbol: string;
  sell_amount: Figure | null;
  buy_symbol: string;
  min_received: Figure | null;
  worth: Figure | null;
  after: Figure | null;
  limit: Figure | null;
  step: number;
  steps: number;
  path: string[];
  never?: string;
};
export type Part = { id: 'signing' | 'money' | 'runway' | 'days'; name: string; grade: Grade | 'days'; grade_words: string; line: string; say: string; retry: boolean };
export type Report = {
  version: number;
  address: string;
  address_short: string;
  kind: 'squads' | 'squads_vault' | 'wallet';
  kind_words: string;
  multisig: string | null;
  vault: string;
  vault_short: string;
  vault_index: number | null;
  sample: boolean;
  banner: string | null;
  as_of: string;
  as_of_words: string;
  verdict: { sentence: string; sub: string; need_work: number; could_not_check: number; fix_ready: boolean };
  parts: Part[];
  signing: Signing | null;
  money: Money;
  runway: Runway;
  market_days: MarketDay[];
  fix: Fix;
  done: string[];
  sources: string[];
};
export type Read = { step: string; title: string; detail: string; state: 'done' | 'now' | 'later' };
export type ShareLink = { token: string; path: string; views: number; made_at: string };
export type CheckupView = {
  /** The check-up's own link; empty on a shared link. */
  id: string;
  address: string;
  kind: string;
  status: 'working' | 'ready' | 'could_not_finish';
  /** Why it could not finish: failed (Solana did not answer; not counted) or notfound. */
  error: '' | 'failed' | 'notfound' | string;
  step: string;
  step_sentence: string;
  step_detail: Record<string, unknown>;
  reads: Read[];
  waiting: number;
  sentence?: string;
  report: Report | null;
  retries: number;
  facts_base: string;
  created_at: string;
  finished_at: string | null;
  /** The maker's browser; Share is the live share link, maker only. */
  mine: boolean;
  share: ShareLink | null;
  shared: boolean;
};

// ---- the client ----
// The maker keeps the secret the core hands back once, in this browser only: it lets them share the report, see its
// views and stop sharing it.
export const MAKER_HEADER = 'X-Checkup-Maker';
const makerKey = (id: string) => `m-checkup-maker:${id}`;
function makerSecret(id: string): string | null {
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
    /* private mode: the report still opens, without the maker's view */
  }
}
const maker = (id: string): HeadersInit => {
  const s = makerSecret(id);
  return s ? { [MAKER_HEADER]: s } : {};
};
const enc = encodeURIComponent;

// Dev only: ?fixture=<state> on a check-up page reads the designer's sample (lib/checkupFixture.ts) instead of the
// core, so every state can be drawn. Not in the built app.
const fixture = async () => (import.meta.env.DEV && typeof location !== 'undefined' && new URLSearchParams(location.search).get('fixture') ? await import('./checkupFixture') : null);

export async function startCheckup(address: string, monthlySpend?: number): Promise<{ id: string; status: string; reused?: boolean }> {
  const fx = await fixture();
  if (fx) return fx.start(address);
  const r = await api<{ id: string; status: string; reused?: boolean; maker_secret?: string }>('/api/checkups', send('POST', { address, monthly_spend: monthlySpend }));
  keepMaker(r.id, r.maker_secret);
  return r;
}
export async function getCheckup(id: string): Promise<CheckupView> {
  const fx = await fixture();
  if (fx) return fx.view(id);
  return api<CheckupView>(`/api/checkups/${enc(id)}`, { headers: maker(id) });
}
/** A shared check-up, as anyone with its link sees it (each open counts one view). */
export async function getShared(token: string): Promise<CheckupView> {
  const fx = await fixture();
  if (fx) return fx.view(token, true);
  return api<CheckupView>(`/api/shares/${enc(token)}`);
}
/** Reads one part again (signing, money or runway); the check-up goes back to working. */
export async function retryPart(id: string, part: string) {
  const fx = await fixture();
  if (fx) return;
  await api(`/api/checkups/${enc(id)}/retry?part=${enc(part)}`, { method: 'POST', headers: maker(id) });
}
export async function share(id: string): Promise<ShareLink> {
  const fx = await fixture();
  if (fx) return { token: 'fxshared', path: '/r/fxshared', views: 0, made_at: '' };
  return api<ShareLink>(`/api/checkups/${enc(id)}/share`, { method: 'POST', headers: maker(id) });
}
export async function stopSharing(id: string) {
  const fx = await fixture();
  if (fx) return;
  await api(`/api/checkups/${enc(id)}/share`, { method: 'DELETE', headers: maker(id) });
}
export async function getFact(base: string, id: number): Promise<FactFull> {
  const fx = await fixture();
  if (fx) return fx.fact(id);
  return api<FactFull>(`${base}facts/${id}`);
}
export const factsBase = (id: string) => `/api/checkups/${enc(id)}/`;

/** The sample Squads, from /api/mode's checkup block; a sample wallet when the core names one. */
export function sampleAddresses(mode: unknown): { squads: string | null; wallet: string | null } {
  const c = ((mode as { checkup?: Record<string, unknown> } | null)?.checkup ?? {}) as Record<string, unknown>;
  const s = (k: string) => (typeof c[k] === 'string' && (c[k] as string).length ? (c[k] as string) : null);
  return { squads: s('sample_squads'), wallet: s('sample_wallet') };
}

/** False on a copy with no Solana connection (/api/mode's checkup.reads_addresses): it checks the sample only, and the
 *  front door says so before anything is pasted. */
export function readsAddresses(mode: unknown): boolean {
  const c = (mode as { checkup?: Record<string, unknown> } | null)?.checkup;
  return !c || c.reads_addresses !== false;
}
/** What a copy with no Solana connection says (product review 2, wording rows 1 to 3; the page's words are the
 *  designer's N1, HANDOFF 5 Dec). */
export const SAMPLE_ONLY = {
  field: 'Mandate is showing sample data only here. It cannot check other addresses.',
  /** the field's line when a snapshot of Mandate's own copy is loaded (HANDOFF 5 Dec, the no-keys snapshot) */
  snapshotField: 'Mandate is showing a snapshot here. It cannot check other addresses.',
  line: 'Mandate is showing sample data only.',
  sub: 'It has no connection to Solana here, so it cannot check other addresses. Nothing was saved.',
  button: 'See the sample Squads'
};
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

// ---- reading a report ----
/** The figure's own fact, the one its dotted underline opens (the core lists it first). */
export const fid = (f: Figure | null | undefined) => f?.fact_ids?.[0] ?? null;
/** A figure printed by format.ts in PRODUCT-VOICE's precision. */
export function fv(f: Figure | null | undefined): string {
  if (!f) return '';
  // the core prints every figure in PRODUCT-VOICE's precision; format.ts covers a figure without its words
  if (f.display) return f.display;
  if (f.value == null) return '';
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
  return '';
}
/** An estimate: "about 1.8%", "about $4,480" (three significant figures). */
export function about(f: Figure | null | undefined): string {
  const t = fv(f);
  if (!t || /^(about|under) /.test(t)) return t;
  if (f?.unit === 'usd' && f.value != null && !f.display) {
    const v = f.value, p = Math.pow(10, Math.max(0, Math.floor(Math.log10(Math.abs(v) || 1)) - 2));
    return 'about ' + usd(Math.round(v / p) * p);
  }
  return 'about ' + t;
}
/** A limit as a sentence says it: 40%. */
export const limitWords = (f: Figure | null | undefined, fallback = 0.4) => pct(f?.value ?? fallback, 0);

export const isWallet = (r: Report) => r.kind === 'wallet';
export const fixShown = (r: Report) => r.fix.status === 'ready' || r.fix.status === 'yourself';
export function joinAnd(xs: string[]) {
  return xs.length < 2 ? (xs[0] ?? '') : xs.slice(0, -1).join(', ') + ' and ' + xs[xs.length - 1];
}
/** The five reads, before the core has listed them. */
export const READS: Read[] = [
  { step: 'reading_address', title: 'Find the address on Solana', detail: 'Is it a Squads, a Squads treasury or a wallet?', state: 'now' },
  { step: 'reading_balances', title: 'List what it holds', detail: 'SOL and every token', state: 'later' },
  { step: 'reading_prices', title: "Get each token's price from CoinGecko", detail: 'Two prices for each token, and where it trades', state: 'later' },
  { step: 'reading_payments', title: 'Work out the spending', detail: 'What left it in the last 90 days, apart from swaps', state: 'later' },
  { step: 'market_days', title: 'See what 2 bad market days would do to what it holds', detail: '10 Oct 2025 and 11 Mar 2023', state: 'later' }
];

/** Dev only: a link keeps ?fixture= so the drawn states follow it. In the built app it returns href as is. */
export function keep(href: string): string {
  if (!import.meta.env.DEV || typeof location === 'undefined') return href;
  const f = new URLSearchParams(location.search).get('fixture');
  if (!f) return href;
  const [p, h] = href.split('#');
  return p + (p.includes('?') ? '&' : '?') + 'fixture=' + enc(f) + (h ? '#' + h : '');
}
/** A Solana address as the front door checks it before sending: 32 to 44 letters and numbers, no 0, O, I or l. */
export const looksLikeAddress = (v: string) => /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(v);
export { ApiError };

/* The front door's one box takes three kinds (HANDOFF 4 Dec, paste box): a coin by its ticker (2 to 10 letters, a
   leading $ allowed), an address (asked of GET /api/resolve before it opens anything), or neither. */
export type Pasted = '' | 'coin' | 'address' | 'bad';
export const pastedKind = (v: string): Pasted =>
  !v ? '' : looksLikeAddress(v) ? 'address' : /^\$?[A-Za-z][A-Za-z0-9]{1,9}$/.test(v) ? 'coin' : 'bad';
export const ticker = (v: string) => v.replace(/^\$/, '').toUpperCase();
/** The coin page (M4, /coin/{ticker or mint}) is built: the front door offers JUP as a sample. */
export const COIN_PAGE = true;
export type Resolved = { kind: 'squads' | 'wallet' | 'mint' | 'coin' | 'unknown'; id: string };
/** What an address is. Null when the core cannot say (its route not there yet, or no answer): the check-up then finds out. */
export async function resolve(q: string): Promise<Resolved | null> {
  if (import.meta.env.DEV && q.startsWith('fixture')) return null;
  try {
    return await api<Resolved>(`/api/resolve?q=${encodeURIComponent(q)}`);
  } catch {
    return null;
  }
}
/** Where the front door sends what was pasted. */
export async function pastedHref(v: string): Promise<string | null> {
  const k = pastedKind(v);
  if (k === 'coin') return `/coin/${encodeURIComponent(ticker(v))}`;
  if (k !== 'address') return null;
  const r = await resolve(v);
  if (r && (r.kind === 'mint' || r.kind === 'coin') && r.id) return `/coin/${encodeURIComponent(r.id)}`;
  // A plain wallet opens Holdings (M3, HANDOFF 4 Dec paste box); Holdings links to the wallet's check-up.
  if (r && r.kind === 'wallet') return `/wallet/${encodeURIComponent(v)}`;
  return `/checkup?a=${encodeURIComponent(v)}`;
}
