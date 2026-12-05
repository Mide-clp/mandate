/**
 * Themes (docs/plan/themes.md, core/internal/themes): market narratives the detector found from cheap numbers, each a
 * proposal until you adopt it, with a thesis and its invalidation once adopted. Every sentence (line, state_line,
 * signal lines, event lines) comes from the core; the console formats figures and times only.
 * Kept beside the screens so parallel branches never edit #lib/api.
 */
import { api } from '#lib/api';
import { apiFetch } from '#lib/api/fetch';

/** DELETE is not on the shared client (#lib/api); the themes screens call it here so no other branch edits that file. */
const del = <T>(path: string) => apiFetch<T>(path, { method: 'DELETE' });

export type ThemeStatus = 'candidate' | 'proposed' | 'active' | 'weakening' | 'invalidated' | 'expired' | 'dismissed';
export type Role = 'leader' | 'catch_up' | 'shovel' | 'member' | 'excluded';
/** crypto: coins against BTC; stocks: US companies against SPY, with a sector or thematic ETF as the yardstick. */
export type Market = 'crypto' | 'stocks';
export type CoinRef = { coingecko_id: string; symbol: string; name?: string; rel_btc_30d?: number | null; rel_30d?: number | null };
/** A stock theme's yardstick: the ETF, its own move against SPY (and QQQ for a tech ETF), and where its holdings came
 * from (nport: the ETF's latest N-PORT filing on SEC EDGAR; curated: the mandate's own list when EDGAR could not be read). */
export type EtfRef = { ticker: string; name: string; rel_spy_30d: number | null; rel_qqq_30d: number | null; holdings_source: '' | 'nport' | 'curated'; holdings_filed: string | null };

export type ThemeRow = {
  id: string; slug: string; name: string; status: ThemeStatus; status_word: string; status_reason: string | null;
  source: 'category' | 'cluster' | 'operator' | 'radar'; operator_sourced: boolean; category_ids: string[];
  first_detected_at: string; adopted_at: string | null; status_at: string; days_since_detected: number;
  claim: string | null; basket_rel_btc_30d: number | null; breadth_30d: number | null; members: number;
  leader: CoinRef | null; catching_up: { coingecko_id: string; symbol: string }[];
  /** 90 daily values of the basket over its benchmark, indexed to 100 at the first day. */
  spark: number[];
  waiting_signoff: number; line: string;
  /** Older rows (before stock themes) carry none of these: a crypto theme against BTC. */
  market?: Market; benchmark?: string; basket_rel_30d?: number | null; etf?: EtfRef | null;
  /** The daily review's word for where the theme is in its life (the status is untouched), and its newest reading:
   * what changed, the cheap note, the rebuild it asked for. Older rows carry neither. */
  stage?: Stage; stage_word?: string; review?: ThemeReviewRef | null;
};
/** The daily review's stage words (core/internal/themes/review.go StageOf). */
export type Stage = 'emerging' | 'building' | 'leading' | 'fading' | 'ended';
/** One thing the review found, in the core's sentence; weight 3 is a turn in the theme, 2 a large move, 1 worth knowing. */
export type ReviewChange = { rule: string; line: string; weight: number };
export type ThemeReviewRef = {
  day: string; stage: Stage; stage_word: string; prev_stage: Stage | null; line: string; changes: ReviewChange[];
  note: string | null; rebuild: string | null; today: boolean;
};
/** One market's newest scan: what it could not do, in the core's notes. */
export type ScanRun = { market: Market; day: string; finished_at: string; ok: boolean; notes: string[]; summary: Record<string, unknown> };
/** The daily review's switch, time, cap and what a day costs (GET /api/themes/review/settings). */
export type ReviewSettings = {
  enabled: boolean; at: string; at_words: string; next_run_at: string; after: string; ai_cap: number; rebuilds_per_day: number;
  last_run_at: string | null; paused: boolean;
  estimate: { note: { usd: number | null; model?: string; sized: boolean; samples: number }; daily_usd: number | null; budget_usd: number | null;
    spent_usd: number | null; within: boolean; sentence: string; rebuild: string };
  rules: string[];
};
/** One reason an entry is on the radar: side now (a trend running) or next (early, unconfirmed). */
export type RadarSignal = { key: string; side: 'now' | 'next'; label: string; line: string; value: number };
export type RadarEntry = {
  day: string; market: Market; key: string; kind: 'now' | 'next'; name: string; now_score: number; next_score: number;
  evidence: { signals: RadarSignal[]; members?: number; big_members?: number; volume_usd?: number; basket_30d?: number; basket_7d?: number;
    breadth_30d?: number; breadth_7d_ago?: number; share_change?: number; share_days?: number; volume_ratio?: number; small_lead_7d?: number;
    benchmark?: string; top?: { id: string; symbol: string; market_cap?: number | null }[] };
  days_seen: number; persistent: boolean; theme_id: string | null; theme_slug?: string | null; label: string;
};
export type RadarBody = { day: string; now: RadarEntry[]; next: RadarEntry[]; counts: { now: number; next: number; persistent: number }; floors: string[] };
export type ThemesBody = {
  now: string; enabled: boolean; ai_cap: number; drafts_today: number; catchup_cap: number;
  counts: { proposed: number; active: number; weakening: number; invalidated: number; watching: number };
  /** The newest scan of each market (none before the first). */
  scans?: ScanRun[];
  /** Per market: how many themes and how many proposals. */
  markets?: Record<Market, { themes: number; proposed: number }>;
  themes: ThemeRow[];
};
export type ThemeDetailRow = ThemeRow & {
  subject_id: string; search_terms: string[]; evidence: Record<string, unknown>; draft: ThemeDraft | null;
  benchmark: string; market: string; created_by: string; horizon_ends: string | null;
};
export type ThemeDraft = { name?: string; claim?: string; drivers?: string[]; search_terms?: string[]; invalidation?: string[]; expressions?: { coingecko_id: string; symbol?: string; role: Role; why?: string }[]; model?: string; at?: string };
export type Thesis = { id: string; version: number; status: string; headline: string; body: string; horizon_months: number; confidence: string; created_at: string; sources: { title: string; url: string }[] };
export type PredicateState = 'holding' | 'tripping' | 'breached' | 'unevaluable';
export type Predicate = {
  predicate_id: string; kind: 'hard' | 'soft'; severity: 'fatal' | 'structural' | 'watch'; claim: string; breach_means?: string | null;
  state: PredicateState; trip_count: number; required: number; last_value: string | null; last_checked_at: string | null;
  metric?: string | null; op?: string | null; threshold?: number | null; unit?: string | null; cadence: 'daily' | 'weekly'; state_line: string;
  /** Why a condition is no fair test: it could never have been one (faulty), or it can hardly ever fail (loose). */
  faulty?: string; loose?: string;
};
export type Member = {
  coingecko_id: string; symbol: string; name: string; role: Role; rank: number | null;
  rel_btc_30d: number | null; rel_btc_7d: number | null; corr_leader: number | null; market_cap: number | null; volume_24h: number | null;
  reason: string | null; set_by: string; unverified: boolean; subject_id: string | null; candidate_id: string | null;
  stage: string; stage_word: string; href: string | null;
  /** coin or stock; the moves against the theme's benchmark (BTC or SPY); a stock's 20 day dollar volume and where its
   * market cap came from (SEC shares outstanding, or the FMP profile). */
  kind?: 'coin' | 'stock'; ticker?: string; rel_30d?: number | null; rel_7d?: number | null; dollar_volume_20d?: number | null; market_cap_source?: string; removed?: boolean;
};
export type Signal = { day: string; kind: string; key: string; score: number | null; evidence: Record<string, unknown>; line: string };
export type ThemeEvent = { at: string; kind: string; line: string };
export type BasketPoint = { day: string; basket: number | null; leader: number | null };
/** A CoinGecko category a crypto theme reads, and how it was matched: seed (a seed coin's own category), name (the
 * theme's name), draft (the draft's merge advice), detector (where the scan found it) or operator (added by you). A
 * category you removed stays listed with removed: true, so the mapping never adds it back. */
export type ThemeCategory = {
  category_id: string; name: string; how: 'seed' | 'name' | 'draft' | 'detector' | 'operator'; how_word: string; set_by: 'mandate' | 'operator';
  removed: boolean; market_cap: number | null; coins: number; seeds: string[];
};
/** A tracked coin whose daily moves against BTC follow a seed's (30 and 90 day correlation): a candidate, not a member. */
export type MovesWith = {
  coingecko_id: string; symbol: string; name: string; with: string; with_symbol: string;
  corr_30d: number | null; corr_90d: number | null; market_cap: number | null; rel_btc_30d: number | null; href: string | null;
};
export type SizeRef = { coingecko_id: string; symbol: string; market_cap: number; ratio: number };
/** "In the same range": coins valued within 0.2x to 5x of a seed's market cap; the nearest three when none is. */
export type Similar = { low: number | null; high: number | null; seeds: SizeRef[]; coins: SizeRef[]; nearest: SizeRef[]; line: string };
export type Peers = {
  categories: ThemeCategory[]; moves_with: MovesWith[]; similar: Similar; seeds: string[]; mapped_at: string | null;
  /** The themes' CoinGecko calls today and their daily ceiling; can_find is false (with find_why) when Themes is off or the allowance is spent. */
  calls_today: number; calls_cap: number; can_find: boolean; find_why: string;
};
export type PeerResult = {
  calls: number; categories: string[]; categories_added: string[]; members_added: string[]; members_removed: string[]; moves_with: string[];
  notes?: string[]; line: string;
};
export type ThemeDetail = {
  theme: ThemeDetailRow; thesis: Thesis | null; building: boolean; predicates: Predicate[]; members: Member[];
  /** A newer version waiting beside the thesis (the daily review's rebuild): you accept or reject it. */
  proposed?: Thesis | null;
  signals: Signal[]; events: ThemeEvent[]; basket: BasketPoint[];
  /** A crypto theme's categories, the coins that move with it and the similar size group; null for a stock theme. */
  peers?: Peers | null;
};
export type SubjectTheme = { id: string; slug: string; name: string; status: ThemeStatus; status_word: string; role: Role; market?: Market; benchmark?: string; stage?: Stage; stage_word?: string };

export const getThemes = () => api.get<ThemesBody>('/api/themes');
export const getTheme = (id: string) => api.get<ThemeDetail>(`/api/themes/${encodeURIComponent(id)}`);
export const getSubjectThemes = (id: string) => api.get<{ themes: SubjectTheme[] }>(`/api/subjects/${encodeURIComponent(id)}/themes`);
export type ThemeVerb = 'adopt' | 'dismiss' | 'close' | 'renew';
export const postThemeVerb = (id: string, verb: ThemeVerb, note?: string) =>
  api.post<{ theme: ThemeRow }>(`/api/themes/${encodeURIComponent(id)}/${verb}`, note ? { note } : undefined);
/** A crypto theme posts { name, coins } as before; a stock theme adds market: 'stocks' and its coins are tickers. */
export const postTheme = (name: string, coins: string[], note?: string, market: Market = 'crypto') =>
  api.post<{ theme: ThemeRow }>('/api/themes', { name, coins, ...(note ? { note } : {}), ...(market === 'stocks' ? { market } : {}) });

const themePath = (id: string) => `/api/themes/${encodeURIComponent(id)}`;

export const getRadar = () => api.get<RadarBody>('/api/themes/radar');
/** Draft opens the entry as a candidate theme the cheap model names; Dismiss keeps it off the radar for 30 days. */
export const postRadarVerb = (market: Market, key: string, verb: 'draft' | 'dismiss') =>
  api.post<{ theme?: ThemeRow; draft_queued?: boolean; dismissed?: boolean }>(`/api/themes/radar/${market}/${encodeURIComponent(key)}/${verb}`);
export const getReviewSettings = () => api.get<ReviewSettings>('/api/themes/review/settings');
export const postRunReview = () => api.post<{ line: string; themes: number; changed: number }>('/api/themes/review/run');
/** A proposed thesis version: accept makes it the one checked every day, reject closes it. */
export const postThesisVerdict = (id: string, verdict: 'accept' | 'reject') => api.post<{ thesis_id: string }>(`/api/thesis/${encodeURIComponent(id)}/${verdict}`);
/** "Find related coins": map the theme to its categories and read their members now (within the daily ceiling). */
export const postFindRelated = (id: string) => api.post<{ result: PeerResult }>(`${themePath(id)}/find`);
export const putThemeCategory = (id: string, cat: string) => api.put<{ category: ThemeCategory; result: PeerResult | null }>(`${themePath(id)}/categories/${encodeURIComponent(cat)}`);
export const deleteThemeCategory = (id: string, cat: string) => del<{ category_ids: string[]; result: PeerResult | null }>(`${themePath(id)}/categories/${encodeURIComponent(cat)}`);
/** Add a coin (role member), exclude one (role excluded) or give one a role. */
export const putThemeMember = (id: string, coin: string, role: Role) => api.put<{ member: { coingecko_id: string; symbol: string; role: Role; set_by: string } }>(`${themePath(id)}/members/${encodeURIComponent(coin)}`, { role });
export const deleteThemeMember = (id: string, coin: string) => del<{ removed: string }>(`${themePath(id)}/members/${encodeURIComponent(coin)}`);
export const getThemeCategories = (q: string) => api.get<{ categories: { category_id: string; name: string; market_cap: number }[] }>(`/api/theme-categories?q=${encodeURIComponent(q)}`);

/** "Leader", "Catch-up", "Picks and shovels", "Member", "Left out". */
export const ROLE_WORD: Record<Role, string> = { leader: 'Leader', catch_up: 'Catch-up', shovel: 'Picks and shovels', member: 'Member', excluded: 'Left out' };

/** The theme's market (older rows: crypto). */
export const marketOf = (t: { market?: Market }): Market => (t.market === 'stocks' ? 'stocks' : 'crypto');
/** What every move is against: BTC for coins, SPY for stocks. */
export const benchOf = (t: { market?: Market; benchmark?: string }): string => t.benchmark || (marketOf(t) === 'stocks' ? 'SPY' : 'BTC');
/** "coin" or "stock", for sentences ("3 stocks beating SPY"). */
export const unitOf = (t: { market?: Market }, n = 2): string => (marketOf(t) === 'stocks' ? (n === 1 ? 'stock' : 'stocks') : n === 1 ? 'coin' : 'coins');
/** The basket's 30 day move against its benchmark (older rows carry only the BTC field). */
export const basketOf = (t: ThemeRow): number | null => t.basket_rel_30d ?? t.basket_rel_btc_30d ?? null;
/** A member's 30 day move against the theme's benchmark. */
export const relOf = (m: { rel_30d?: number | null; rel_btc_30d?: number | null }): number | null => m.rel_30d ?? m.rel_btc_30d ?? null;

/** A move against the benchmark in percent, signed, one decimal under 10: "+21%", "-3.4%", "n/a". */
export function pct(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'n/a';
  const a = Math.abs(v);
  const s = a < 10 ? a.toFixed(1).replace(/\.0$/, '') : Math.round(a).toString();
  return `${v > 0 ? '+' : v < 0 ? '-' : ''}${s}%`;
}

/** Split the operator's coin list: commas, spaces or new lines; empty bits dropped. */
export const splitCoins = (s: string) => s.split(/[\s,;]+/).map((x) => x.trim()).filter(Boolean);

/** The lozenge tone of a status: the word always carries it, the colour only repeats it. */
export function toneOf(s: ThemeStatus): 'ok' | 'warn' | 'danger' | 'act' | 'quiet' {
  switch (s) {
    case 'active': return 'ok';
    case 'weakening': return 'warn';
    case 'invalidated': return 'danger';
    case 'proposed': return 'act';
    default: return 'quiet';
  }
}

/** The stage word as the console names it (the core's stage_word wins when present). */
export const STAGE_WORD: Record<Stage, string> = { emerging: 'Emerging', building: 'Building', leading: 'Leading', fading: 'Fading', ended: 'Ended' };
/** What each stage means, for the stamp's tip. */
export const STAGE_MEANS: Record<Stage, string> = {
  emerging: 'Found and drafted, not adopted yet.',
  building: 'Adopted and checked daily; the move is still forming.',
  leading: 'Ahead of its benchmark with more than half its members up.',
  fading: 'Weakening, or its 30 day strength has fallen for most of 5 days.',
  ended: 'Invalidated, run its course or closed.',
};

/**
 * The theme upside pick (migration 0059; operator, 22 Oct 2026: "an agent in themes that select or show best asset with
 * the best future upscale as recommendation for buy"). Ranked in code once a day per adopted theme, with one cheap AI
 * call for the reasoning. GET /api/themes/{id}/upside; Research this is POST /api/themes/{id}/upside/research. Nothing
 * is bought: the page's actions are the operator's.
 */
export type UpsideFigures = {
  rel_30d: number | null; rel_7d: number | null; vol_ratio: number | null; market_cap: number | null; volume: number | null;
  theme_median_30d: number | null; basket_30d: number | null; base_median_30d: number | null; base_above_15?: number | null; base_n: number;
  value_gap_pct: number | null; value_word: string | null; report_day: string | null;
};
export type UpsideEntry = {
  coingecko_id: string; symbol: string; name: string | null; subject_id: string | null; role: string; score: number;
  signals: Record<string, number>; figures: UpsideFigures; liquid: boolean; safe: boolean; safety: string; eligible: boolean;
  report_id: string | null; catalysts: string[];
};
export type UpsideReason = {
  coingecko_id: string; bull_case: string; catalyst: { event: string; when: string; dated: boolean }; horizon_days: number;
  risks: string[]; invalidation: string;
};
export type UpsidePickRow = {
  theme_id: string; day: string; status: 'ranked' | 'reasoned' | 'failed'; picks: UpsideEntry[]; ranked: UpsideEntry[];
  reasoning: UpsideReason[] | null; previous_top: string | null; model: string | null; cost_usd: number | null; error: string | null;
  created_at: string; reasoned_at: string | null;
};
export type ThemeUpside = { theme_id: string; pick: UpsidePickRow | null; line?: string };
export const getThemeUpside = (id: string) => api.get<ThemeUpside>(`/api/themes/${encodeURIComponent(id)}/upside`);
export const postUpsideResearch = (id: string, subjectId: string) =>
  api.post<{ existing: boolean; line: string }>(`/api/themes/${encodeURIComponent(id)}/upside/research`, { subject_id: subjectId });

