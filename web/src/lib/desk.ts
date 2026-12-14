// The coin desk (core/internal/desk). GET /api/coin/{q} gives one coin's page and its four tabs.
// GET /api/changed gives Home's "Changed since yesterday". GET /api/search gives the lookup's list.
// The core writes every sentence about a change of state in code. The page only lays it out.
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
  /** The head price. as_of is the time of the read, if the core gives it. */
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
  /** True while the note's conditions are in the daily check: its call runs, or someone has the coin in a wallet or on a list. */
  checked_daily?: boolean;
  writing_since?: string;
  facts_base: string;
  /** Three outcomes in the call's own classes, with the call first. The chances add to 100. No outcome is a price. */
  ways?: { text: string; chance: number; why: string }[];
  risks?: Claim[];
  open_questions?: string[];
  /** The parts that code adds up to make "how sure". */
  sure_parts?: { label: string; points: number; max: number }[];
  dive?: { id: number | string; at: string; sources: number; claims: number; kept: number } | null;
  /** Set when the coin was researched again because a condition of its note broke: when, and what came of it. */
  researched_again?: { at: string; line: string } | null;
  /** The research engine's ids for this coin. The full research opens at /research/assets/{subject_id}. */
  research?: { subject_id: string; bundle_id?: string | null } | null;
  asks?: Ask[];
  /** The move since the note: points against the benchmark, and the day of 7. */
  so_far?: { points: number; day: number } | null;
};
export type Ask = { question: string; asked_at: string; fresh?: boolean; answer: string; would_change: string[]; sources: { claim: string; source: string; date: string }[]; gaps: string[] };
/** A coin from CoinGecko's list, as the search gives it. It does not say if Mandate has research on the coin. */
export type SearchMatch = { id: string; symbol: string; name: string; mint: string; image?: string | null; price_usd?: number | null };

export const getDesk = (q: string) => api<Desk>(`/api/coin/${encodeURIComponent(q)}`);
export const searchCoins = (q: string) => api<{ coins: SearchMatch[] }>(`/api/search?q=${encodeURIComponent(q)}`).then((r) => r.coins);
/** The groups of facts, in the Facts tab's order. The tab prints "liquidity" as "Pools and trading". */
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
/** "5 Dec 2026". */
export const ddy = (iso: string | null | undefined) => (iso ? `${dd(iso)} ${new Date(iso).getUTCFullYear()}` : '');

/** Where a call is in its week: open while the week runs, due when the week has ended and the result is not in yet, marked with its result. */
export type CallStage = 'open' | 'due' | 'marked';
export const callStage = (c: { due_at?: string | null; result?: unknown; marked?: unknown } | null | undefined, now = Date.now()): CallStage =>
  c?.result || c?.marked ? 'marked' : c?.due_at && Date.parse(c.due_at) <= now ? 'due' : 'open';
/** "The week ended on 13 Dec. It is marked as soon as the closing prices are in." */
export const dueLine = (due: string | null | undefined) => `The week ended${due ? ` on ${dd(due)}` : ''}. It is marked as soon as the closing prices are in.`;
/** "Marked wrong on 13 Dec". */
export const markedHead = (r: { right: boolean; at: string }) => `Marked ${r.right ? 'right' : 'wrong'} on ${dd(r.at)}`;
/** "Marked wrong on 13 Dec: USELESS ended the week 2.6% ahead of SOL, inside the 5% band." */
export const markedLine = (c: Pick<Call, 'said' | 'band_points' | 'result'>) => {
  const r = c.result;
  if (!r) return '';
  const band = c.band_points || 5;
  const where = r.came === 'within' ? `, inside the ${band}% band` : c.said === 'within' ? `, outside the ${band}% band` : '';
  return `${markedHead(r)}: ${r.words.replace(/\.$/, '')}${where}.`;
};
/** A call's words once its week is over: "Needed to end the week more than 5% ahead of SOL's move". */
export const saidPast = (words: string) => words.replace(/^Ends\b/, 'Needed to end');
