// The coin desk (core/internal/desk): GET /api/coin/{q} for one coin's page and its four tabs, GET /api/changed for
// Home's "Changed since yesterday", GET /api/search for the lookup's list. Every sentence that tells a change of state
// comes from the core, composed in code; the page only lays it out.
import { api } from '$lib/api';

export type DeskState = 'ready' | 'writing' | 'limit' | 'thin' | 'none' | 'stopped' | 'dead' | 'not_found' | 'not_solana';
export type CondState = 'holds' | 'out' | 'broken' | 'unknown';
export type Group = 'social' | 'news' | 'holders' | 'liquidity' | 'safety' | 'market';

export type Claim = { text: string; facts: number[] };
export type Result = { right: boolean; came: string; points: number; words: string; at: string };
export type Call = {
  benchmark: string;
  said: 'ahead' | 'behind' | 'within' | string;
  said_words: string;
  confidence: number;
  confidence_before: number | null;
  band_points: number;
  due_at: string | null;
  result: Result | null;
  stands: boolean;
  off_since: string | null;
};
export type Note = {
  id: number;
  version: number;
  engine: boolean;
  written_at: string | null;
  fingerprint: string;
  tx: string;
  fingerprint_at: string | null;
  headline: string;
  call: Call | null;
  case_for: Claim[];
  case_against: Claim[];
  what_changed: string[];
};
export type TrendPoint = { at: string; value: number };
export type Fact = {
  n: number;
  id: number;
  key: string;
  group: Group;
  label: string;
  display: string;
  sub?: string;
  source: string;
  where?: string;
  as_of: string | null;
  response_hash?: string;
  used: string[];
  trend: TrendPoint[];
};
export type Level = { level: 'ok' | 'watch' | 'risk' | 'unknown'; reason: string };
export type Missing = { group: Group; label: string; reason: string };
export type News = { title: string; url: string; publisher?: string; published?: string };
export type Check = { at: string; value: number | null; display: string; state: CondState; streak: number; reason?: string };
export type Condition = {
  n: number;
  id?: number;
  text: string;
  limit: number | null;
  limit_text: string;
  kind: 'counted' | 'event';
  severity: string;
  weight: string;
  breach_means: string;
  value_at_freeze: number | null;
  at_freeze: string;
  persistence: number;
  fact: number | null;
  state: CondState;
  streak: number;
  trip_count: number;
  now: string;
  changed_at: string | null;
  first_trip_at: string | null;
  broken_at: string | null;
  sources: string[];
  checks: Check[];
};
export type Event = { at: string; condition: number; from: string; to: string; state: CondState; head: string; text: string };
export type Change = { coin: string; coin_id: string; state: CondState | 'fact'; head: string; text: string; condition: number; href: string; at: string };
export type Version = {
  version: number;
  note_id: number;
  written_at: string | null;
  said: string;
  said_words: string;
  confidence: number;
  confidence_before: number | null;
  result: Result | null;
  due_at: string | null;
  fingerprint: string;
  tx: string;
  what_changed: string[];
  current: boolean;
};
export type Desk = {
  state: DeskState;
  q: string;
  id: string;
  symbol: string;
  name: string;
  mint: string;
  line?: string;
  researchable?: boolean;
  rule?: string;
  trades_24h?: number;
  pool_usd?: number;
  rules?: { min_value: number; min_trades_24h: number; min_pool_usd: number; max_coins: number };
  /** The head price; as_of is when it was read, when the core says. */
  price: { value: number; display: string; as_of?: string | null } | null;
  vs_bench_7d: { points: number; words: string; benchmark: string } | null;
  note: Note | null;
  facts: Fact[];
  facts_at: string | null;
  checks: Partial<Record<Group, Level>>;
  x_search: string | null;
  news: News[];
  missing: Missing[];
  conditions: Condition[];
  events: Event[];
  changed: Change[];
  versions: Version[];
  last_check_at: string | null;
  daily_checks: number;
  record_since: string | null;
  /** The hour (UTC) the daily check starts. */
  check_hour: number;
  writing_since?: string;
  facts_base: string;
  /** Three outcomes in the call's own classes, the call's first; the chances add to 100. Never a price. */
  ways?: { text: string; chance: number; why: string }[];
  risks?: Claim[];
  open_questions?: string[];
  /** The parts "how sure" is added from, in code. */
  sure_parts?: { label: string; points: number; max: number }[];
  dive?: { id: number | string; at: string; sources: number; claims: number; kept: number } | null;
  /** The research engine's ids for this coin: the full research opens at /research/assets/{subject_id}. */
  research?: { subject_id: string; bundle_id?: string | null } | null;
  asks?: Ask[];
  /** Since the note was written: points against the benchmark, and the day of 7. */
  so_far?: { points: number; day: number } | null;
};
export type Ask = { question: string; asked_at: string; fresh?: boolean; answer: string; would_change: string[]; sources: { claim: string; source: string; date: string }[]; gaps: string[] };
export type ChangedOut = { rows: Change[]; more: number; last_check_at: string | null; first_day: boolean };
/** A coin from CoinGecko's list as the search gives it. Nothing in it says whether Mandate has researched the coin. */
export type SearchMatch = { id: string; symbol: string; name: string; mint: string; image?: string | null; price_usd?: number | null };

export const getDesk = (q: string) => api<Desk>(`/api/coin/${encodeURIComponent(q)}`);
export const getChanged = () => api<ChangedOut>('/api/changed');
export const searchCoins = (q: string) => api<{ coins: SearchMatch[] }>(`/api/search?q=${encodeURIComponent(q)}`).then((r) => r.coins);

/** A condition's state as the page prints it, with its glyph. */
export const STATE: Record<string, [string, 'check' | 'alert' | 'cross' | 'gap' | 'dot']> = {
  holds: ['Within limit', 'check'],
  out: ['Outside its limit', 'alert'],
  broken: ['Broken', 'cross'],
  unknown: ['Could not check', 'gap'],
  fact: ['A fact moved', 'dot']
};
/** A check tile's level, with its glyph. */
export const LEVEL: Record<string, [string, 'check' | 'eye' | 'alert' | 'gap']> = {
  ok: ['OK', 'check'],
  watch: ['Worth watching', 'eye'],
  risk: ['At risk', 'alert'],
  unknown: ['Could not check', 'gap']
};
/** The groups of facts in the order the Facts tab draws them; "liquidity" is printed "Pools and trading". */
export const GROUPS: [Group, string][] = [
  ['social', 'Social activity'],
  ['news', 'News'],
  ['holders', 'Holders'],
  ['liquidity', 'Pools and trading'],
  ['safety', 'Safety'],
  ['market', 'Market']
];
export const GROUP_NAME = Object.fromEntries(GROUPS) as Record<Group, string>;

/** How a condition is checked. */
export const how = (c: Condition) => (c.kind === 'event' ? 'Needs 2 sources that agree' : 'Read once a day');

const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
/** "14 Dec", a day as the desk prints it. */
export const dd = (iso: string | null | undefined) => {
  if (!iso) return '';
  const t = new Date(iso);
  return `${t.getUTCDate()} ${MON[t.getUTCMonth()]}`;
};
/** "14 Dec, 11:00 UTC". */
export const ddt = (iso: string | null | undefined) => {
  if (!iso) return '';
  const t = new Date(iso);
  return `${dd(iso)}, ${String(t.getUTCHours()).padStart(2, '0')}:${String(t.getUTCMinutes()).padStart(2, '0')} UTC`;
};
/** "14:00 UTC on 8 Dec". */
export const atOn = (iso: string | null | undefined) => {
  if (!iso) return '';
  const t = new Date(iso);
  return `${String(t.getUTCHours()).padStart(2, '0')}:${String(t.getUTCMinutes()).padStart(2, '0')} UTC on ${dd(iso)}`;
};
/** "5 Dec 2026". */
export const ddy = (iso: string | null | undefined) => (iso ? `${dd(iso)} ${new Date(iso).getUTCFullYear()}` : '');

/** A condition's state note: the streak, the day it broke, or why it could not be checked. */
export function stateNote(c: Condition): string {
  if (c.state === 'out') return `${c.streak} of ${c.persistence} checks in a row`;
  if (c.state === 'broken' && c.broken_at) return `on ${dd(c.broken_at)}`;
  if (c.state === 'unknown') return c.checks[c.checks.length - 1]?.reason ?? '';
  return '';
}

/** The conditions count line under the head: "All 6 conditions are within their limits." and the rest. */
export function condLine(cs: Condition[]): string {
  const n = cs.length;
  if (!n) return '';
  const t = { holds: 0, out: 0, broken: 0, unknown: 0 } as Record<CondState, number>;
  cs.forEach((c) => t[c.state]++);
  if (t.holds === n) return n === 1 ? 'The one condition is within its limit.' : n === 2 ? 'Both conditions are within their limits.' : `All ${n} conditions are within their limits.`;
  let s = `${t.holds} of ${n} conditions are within their limits.`;
  if (t.out) s += ` ${t.out} ${t.out === 1 ? 'is outside its limit' : 'are outside their limits'}.`;
  if (t.broken) s += ` ${t.broken} ${t.broken === 1 ? 'has' : 'have'} broken.`;
  if (t.unknown) s += ` Mandate could not check ${t.unknown} at the last check.`;
  return s;
}

/** "ahead of SOL", the call as a sentence carries it. */
export const saidLower = (c: Call | null | undefined) => (c?.said_words ? c.said_words.charAt(0).toLowerCase() + c.said_words.slice(1) : '');

/** The rule a call is right by. */
export function rightIf(sym: string, c: Call): string {
  const band = c.band_points || 5;
  const bench = c.benchmark === 'BTC' ? 'Bitcoin' : c.benchmark || 'SOL';
  if (c.said === 'within') return `Right if the two end the week within ${band} points of each other.`;
  return `Right if ${sym} ends the week more than ${band} points ${c.said === 'ahead' ? 'ahead of' : 'behind'} ${bench}.`;
}

/** The fixed sentence the coin and wallet pages carry. */
export const NEVER_TRADES = 'Mandate only writes down and checks. It never trades.';
/** The footer on every coin tab. */
export const FOOT = 'Not financial advice. Each note shows its date and its sources · Times are UTC · Powered by CoinGecko API';
