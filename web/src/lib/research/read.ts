// The research on a coin in one read (GET /api/coin/{q}/research, docs/RESEARCH-API.md): shared by everyone who opens
// the coin, and reading it starts nothing. Each section has its own state and a sentence to show when it is not filled.
import { api } from '$lib/api';

export type PartState = 'ready' | 'gathering' | 'coming' | 'stopped' | 'none';
export type Part = { state: PartState; at: string | null; due_at: string | null; line: string };
export type SectionKey = 'overview' | 'price' | 'thesis' | 'research' | 'valuation' | 'questions' | 'onchain' | 'recent' | 'record';

export type Level = 'ok' | 'look' | 'risk' | 'unknown' | null;
export type Figure = {
  key: string; label: string; value: number | null; display: string; sub: string; level: Level;
  source: string; source_url: string | null; at: string | null; trend: { at: string; value: number }[];
};
export type Source = { name: string; url: string | null; kind: 'data' | 'project' | 'news' | 'social' | 'chain' | string; opened: boolean; opened_at: string | null };
export type ReadLink = { label: string; url: string; kind: string; from: string };

export type Overview = { profile: { text: string; source: Source | null }; categories: string[]; kind: string; figures: Figure[]; researched_since: string | null; line: string };
export type PriceRead = {
  usd: number | null; at: string | null; source: string; sources?: string[]; floor?: { usd: number | null; display: string; line: string } | null; first?: { usd: number | null; at: string | null } | null;
  change_pct: Record<string, number | null>; vs_sol_pct: Record<string, number | null>; ranges: string[];
  series: Record<string, { t: number; v: number }[]>; volume: Record<string, { t: number; v: number }[]>;
};
export type Condition = {
  id: string; text: string; measure: string; limit: number | null; limit_display?: string; now: number | null; now_display: string;
  status: 'holds' | 'close' | 'broken' | 'unknown'; checked_at: string | null; broken_at: string | null; back_at?: string | null; line: string;
  weight: 'must_hold' | 'structural' | 'watch' | ''; kind: 'number' | 'news' | ''; direction: 'above' | 'below' | ''; why: string;
  value_when_written: number | null; value_when_written_display: string; gap_display: string; streak: number | null; needed: number | null;
  readings: { at: string; value: number }[];
};
export type ThesisRead = {
  state: 'holds' | 'close' | 'broken' | null; confidence: number | null; claim: string; stance: 'ahead' | 'level' | 'behind' | null;
  benchmark: string; horizon_days: number | null; written_at: string | null; version: number | null; conditions: Condition[];
  next_check_at: string | null; for_holders: { status: 'steady' | 'look' | 'act'; line: string; steps: string[] };
  changes: string[]; versions: { version: number; written_at: string; claim: string; state: string }[]; measures: string[];
};
export type Claim = {
  id: string; researcher: 'project' | 'social' | 'story' | 'onchain' | 'against' | string; text: string; topic: string; supports: boolean;
  source: Source; fact: string | null; counted: boolean; effect?: 'adds' | 'against' | 'takes_off' | 'none' | null; basis: 'fact' | 'opened' | 'reported' | 'unopened' | string; quote: string;
  challenge: { text: string; outcome: 'held' | 'less_weight' | 'taken_out' | 'unchecked' | string; settle: string } | null;
};
export type ResearchRead = {
  written_at: string | null; summary: string; analysts: number;
  view: { confidence: number | null; direction: 'ahead' | 'level' | 'behind' | null; benchmark: string; horizon_days: number | null; line: string; chances?: { ahead: number; level: number; behind: number } | null; band_points?: number | null; conditions?: Condition[]; conditions_state?: 'holds' | 'close' | 'broken' | 'unchecked' | null; next_check_at?: string | null };
  parts: { researcher: string; label: string; state: string; summary: string; claims: number; kept: number }[]; against: string;
  dives: { id: string; started_at: string; finished_at: string | null; state: string; strength: number | null; direction: string | null }[];
  ways: { name: 'bull' | 'base' | 'bear' | string; outcome?: 'ahead' | 'level' | 'behind' | null; chance: number | null; move_pct: number | null; horizon_days: number | null; line: string; why: string }[];
  invalidation: string[];
  balance: { supporting: number; contradicting: number; strongest_for: { id: string; text: string } | null; strongest_against: { id: string; text: string } | null };
  claims: Claim[]; risks: { severity: 'high' | 'medium' | 'low' | string; text: string; claim_ids: string[] }[]; open_questions: string[];
  strength: { score: number | null; evidence?: number | null; penalty?: number | null; risk_claims?: number | null; of: number; word: 'thin' | 'fair' | 'strong' | null; line: string; parts: { key: string; label: string; points: number; max: number; claims: number; line: string }[] };
  conclusions: string[];
};
export type ValuationRead = {
  score: number | null; word: 'cheap' | 'fair' | 'dear' | null; fair_value_usd: number | null; low_usd: number | null; high_usd: number | null; gap_pct: number | null;
  confidence: 'low' | 'medium' | 'high' | null; line: string; method: string[];
  compared_with: { name: string; symbol: string; figure: string; value: number | null; display: string; source: Source }[]; written_at: string | null;
  /** false: Mandate cannot put a fair value on it yet, and line says why; no fair value, word or score then. */
  valued?: boolean; basis_line?: string | null; cases?: ValCase[] | null; bases?: ValBasis[] | null;
  peers?: { category: string; line: string; coins: ValPeer[] } | null;
};
export type ValCase = { name: string; label: string; probability: number | null; target_usd: number | null; display: string; basis: string };
export type ValBasis = { key: string; label: string; multiple: number | null; peer_median: number | null; peers_used: number | null; implied_usd: number | null; display: string; used: boolean };
export type ValPeer = { symbol: string; name: string; market_cap_usd: number | null; fees_30d_usd: number | null; volume_24h_usd: number | null; fees_multiple: number | null; volume_multiple: number | null };
export type Check = { key: string; label: string; level: 'ok' | 'look' | 'risk' | 'unknown'; value: string; limit: string; line: string };
export type Pool = { dex: string; pair: string; address: string; url: string; money_usd: number | null; volume_24h_usd: number | null; share: number | null; opened_at: string | null };
export type Onchain = {
  figures: Figure[];
  contract: {
    mint: string; program: string | null; decimals: number | null; supply: number | null;
    mint_authority: { open: boolean | null; address: string | null; line: string }; freeze_authority: { open: boolean | null; address: string | null; line: string };
    extensions: string[]; at: string | null;
  };
  holders: { count: number | null; top10_share: number | null; top: { rank: number; address: string; share: number; label: string }[]; trend: { at: string; value: number }[]; line: string };
  pools: Pool[]; pools_line: string;
  origin: { launchpad: string | null; created_at: string | null; creator: string | null; creator_share: number | null; line: string };
  tags: string[]; checks: Check[];
};
export type Recent = { at: string; kind: 'news' | 'research' | 'condition' | 'fact' | 'social' | string; text: string; source: Source | null };
export type RecordRead = {
  history: { at: string; text: string }[];
  past_calls?: { written_at: string; line: string; benchmark: string; horizon_days: number | null; checked_at: string | null; outcome: 'right' | 'wrong' | 'open' | string; result_line: string }[];
  gaps: { what: string; line: string }[]; sources: { name: string; kind: string; count: number; opened: number; last_at: string | null }[];
  find_it: ReadLink[]; project: ReadLink[]; social: Figure[]; news_read_at: string | null;
};
export type CoinRead = {
  coin: { mint: string; symbol: string; name: string; image: string | null };
  state: 'ready' | 'partial' | 'gathering' | 'none' | 'dead'; line: string; built_at: string | null; next_refresh_at: string | null;
  sections: Record<SectionKey, Part>;
  conditions?: { state: 'holds' | 'close' | 'broken' | null; total: number; holding: number; close: number; broken: number; not_checked: number; line: string } | null;
  overview: Overview; price: PriceRead; thesis: ThesisRead; research: ResearchRead; valuation: ValuationRead;
  questions: { open: boolean; fresh_reading: boolean; per_day: number; suggested: string[] };
  onchain: Onchain; recent: Recent[]; record: RecordRead;
};

export const getCoinRead = (q: string) => api<CoinRead>(`/api/coin/${encodeURIComponent(q)}/research`);

/** A level in the page's marks: fine, worth a look, a risk, not known. */
export const LEVEL: Record<string, ['holds' | 'out' | 'broken' | 'unknown', string]> = {
  ok: ['holds', 'Fine'], look: ['out', 'Worth a look'], risk: ['broken', 'A risk'], unknown: ['unknown', 'Not known']
};
/** Whose words credit a source: CoinGecko and GeckoTerminal are credited in their own form, the rest by name. */
export const creditOf = (source: string): 'market' | 'onchain' | null => (/geckoterminal/i.test(source) ? 'onchain' : /coingecko/i.test(source) ? 'market' : null);
/** The sources of a set of figures that are named plainly (everything but CoinGecko and GeckoTerminal). */
export const otherSources = (figs: { source: string }[]) => [...new Set(figs.map((f) => f.source).filter((s) => s && !creditOf(s)))];
/** A short address for reading, the whole one kept for the link. */
export const shortAddr = (a: string) => (a.length > 12 ? `${a.slice(0, 4)}…${a.slice(-4)}` : a);
