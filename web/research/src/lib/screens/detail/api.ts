/**
 * Read thunks and types for the three detail pages (Subject, Deep dive, AI session), over the endpoints the Go core
 * already serves plus GET /api/subjects/{id}/cost (core/internal/api/detail.go). Kept beside the screens so parallel
 * branches never edit the same lines of src/lib/api/index.ts; the names follow orval's.
 */
import { api, type Subject, type Bundle, type UndoTicket } from '#lib/api';
import type { AssetIdentity } from '#lib/components/identity';

/** The asset row; `labels` are its mandate labels (subjects.labels: Meme, Protocol, ... Stock), never a source's categories. */
export type SubjectRow = Omit<Subject, 'reports' | 'best_score'> & { labels?: string[] };
/** The value axis (M8) as the core serves it on report rows; absent before a report has one. */
export type ValueCols = {
  value_score?: number | null; value_word?: string | null; value_band?: string | null; value_gap_pct?: number | null;
  value_low_pct?: number | null; value_high_pct?: number | null; value_confidence?: number | null; value_anchor_usd?: number | null; value_version?: string | null;
};
export type ReportRow = { id: string; run_id: string; created_at: string; confidence: number | null; score_total: number | null; score_version: string | null; summary: string | null } & ValueCols;
/** What the mint resolver found for an asset (GET /api/subjects/{id} token); null until it has run. */
export type TokenInfo = {
  solana_mint: string | null; coingecko_id: string | null; symbol: string | null; source: string | null; confidence: number;
  tradeable: boolean; note: string | null; resolved_at: string; checked_at: string;
};
export type ScoreComponent = { points: number; max: number; why: string; rows: number; support?: number; contra?: number; coverage?: number };
export type ScoreComponents = { components?: Record<string, ScoreComponent>; penalty?: number; risk_rows?: number; total?: number; version?: string };
export type FullReport = {
  id: string; subject_id: string; run_id: string; created_at: string; summary: string | null; thesis: string | null; counter_thesis: string | null;
  confidence: number | null; unknowns: string[] | null; risks: string[] | null; blocked_fetches: string[] | null; score_total: number | null;
  score_components: ScoreComponents | null; score_version: string | null; scored_at: string | null;
} & ValueCols;
export type Evidence = {
  id: number; component?: string | null; source_type?: string | null; source_url: string | null; retrieved_at: string | null; published_at?: string | null;
  claim: string; excerpt: string | null; supports: boolean; reliability: string | null; snapshot_hash?: string | null;
};
export type Snapshot = { hash: string; url: string; fetched_at: string; bytes: number; path: string };
export type Valuation = {
  mechanism?: string; value_measured_in?: string; fair_value_basis?: string; market_implied?: string; gap?: string;
  catalysts?: string[]; comparables?: unknown[]; margin_of_safety?: string;
};
/** The researcher's structured output as stored on the run (runs.report): the report row plus the call itself. */
export type RunOutput = {
  direction?: string | null; horizon_days?: number | null; confidence?: number | null; valuation?: Valuation | null; what_market_misses?: string | null;
  subject?: string | null; summary?: string | null; thesis?: string | null; counter_thesis?: string | null; claims?: unknown[]; [k: string]: unknown;
};
export type ToolCall = { id: number; ts: string; tool: string; input: Record<string, unknown> };
export type RunRow = {
  id: string; job_id: string | null; status: string; model: string | null; prompt_version: string | null; started_at: string; finished_at: string | null;
  cost_usd: number | string | null; turns: number | null; report: RunOutput | null; error: string | null;
};
export type RunDetail = { run: RunRow; tool_calls: ToolCall[]; evidence: Evidence[] };
export type LedgerRow = {
  id: number; run_id: string | null; bundle_id: string | null; subject_id: string | null; kind: string; provider: string; model: string; called_at: string; turn: number;
  cost_usd: string | null; unpriced_reason: string | null; usage_raw: Record<string, unknown> | null; rate_tier?: string | null;
};
export type RunLedger = { run_id: string; calls: number; cost_usd: string | null; unpriced_calls: number; rows: LedgerRow[] };
export type LifeEvent = { id: number; from_status: string | null; to_status: string; reason: string | null; actor: string | null; ts: string };
/** A deep dive role's stage (core/internal/roles): research, then the challenge (the devil's advocate), then the review. */
export type RoleStage = 'research' | 'challenge' | 'review';
/** One role a bundle's kind runs, from the core's roles registry: a stock's are business, fundamentals, ownership,
 *  news, technicals (in code), its own devil's advocate and the final review; a coin's the four crypto researchers,
 *  the devil's advocate and the final review. */
export type BundleRole = { role: string; agent: string; market: string; stage: RoleStage; by: 'ai' | 'code'; label: string; short: string; note?: string };
export type BundleRun = {
  id: string; role: string | null; provider: string | null; loop: string | null; model: string | null; agent_version: string | null; status: string;
  cost_usd: number | string | null; turns: number | null; started_at: string; finished_at: string | null; error: string | null; evidence_rows: number; tool_calls: number;
  /** Set by a core with the roles registry; an older core leaves them out. */
  stage?: RoleStage; label?: string; short?: string; by?: 'ai' | 'code'; note?: string;
};
/** The counts under the flow, from the core. */
export type BundleSummary = { researchers: number; claims: number; code_claims: number; objections: number; failed_tries: number };
export type Attack = { target_claim_id: string; attack: string; verdict: string; resolving_fact: string | null; evidence_claim_id: string | null };
export type BundleReport = { id: string; score_total: number | null; confidence: number | null; direction: string | null; horizon_days: number | null; summary: string | null; benchmark?: string | null };
export type BundleRow = { id: string; subject_id: string | null; job_id: string | null; status: string; budget_usd: number | string | null; cost_usd: number | string | null; started_at: string; finished_at: string | null; error: string | null; versions: Record<string, string> | null; market?: string };
export type BundleDetail = { bundle: BundleRow; runs: BundleRun[]; attacks: Attack[]; report: BundleReport | null; plan?: BundleRole[]; summary?: BundleSummary };
export type SubjectCost = {
  subject_id: string; cost_usd: string; calls: number; unpriced_calls: number; estimated_unpriced_usd: string; sessions: number; deep_dives: number;
  first_at: string | null; last_at: string | null;
};

const enc = encodeURIComponent;
export const getSubject = (id: string) =>
  api.get<{ subject: SubjectRow & { dead_token?: { since?: string; reason?: string } | null }; reports: ReportRow[]; token?: TokenInfo | null }>(`/api/subjects/${enc(id)}`);
/** The value axis of a report row, in ValueScale's shape; null when the report has none. */
export const valueOf = (r: ValueCols | null | undefined) =>
  r && r.value_word && r.value_score != null
    ? { score: Number(r.value_score), word: r.value_word, band: r.value_band ?? 'unrated', gap_pct: r.value_gap_pct ?? null, low_pct: r.value_low_pct ?? null, high_pct: r.value_high_pct ?? null }
    : null;
export const getSubjectEvents = (id: string) => api.get<LifeEvent[]>(`/api/subjects/${enc(id)}/events`);
/** Null when the core predates the endpoint (an unknown /api path answers with the SPA page, which is not JSON). */
export const getSubjectCost = (id: string) => api.get<SubjectCost>(`/api/subjects/${enc(id)}/cost`).catch(() => null);
/** GET /api/subjects/{id}/identity: the full address, pools, direct links, project links and provenance (read only). */
export const getIdentity = (id: string) => api.get<AssetIdentity>(`/api/subjects/${enc(id)}/identity`);
export const getReport = (id: string) => api.get<{ report: FullReport; evidence: Evidence[]; snapshots: Snapshot[] }>(`/api/reports/${enc(id)}`);
export const getRun = (id: string) => api.get<RunDetail>(`/api/runs/${enc(id)}`);
export const getRunLedger = (id: string) => api.get<RunLedger>(`/api/runs/${enc(id)}/ledger`);
/** The engine's own name for the challenge role is shown as "The case against" wherever it is a label. */
const ours = (s: string) => s.replace(/Devil['’]s advocate/g, 'The case against').replace(/devil['’]s advocate/g, 'the case against');
const relabel = <T,>(v: T): T => {
  if (Array.isArray(v)) return v.map(relabel) as T;
  if (v && typeof v === 'object') { const o = v as Record<string, unknown>; for (const k of Object.keys(o)) { if ((k === 'label' || k === 'short') && typeof o[k] === 'string') o[k] = ours(o[k] as string); else if (o[k] && typeof o[k] === 'object') relabel(o[k]); } }
  return v;
};
export const getBundle = (id: string) => api.get<BundleDetail>(`/api/bundles/${enc(id)}`).then(relabel);
export const listBundles = () => api.get<Bundle[]>('/api/bundles');
export const putStatus = (id: string, status: 'watchlist' | 'vetoed' | 'promoted', reason = '') =>
  api.put<UndoTicket>(`/api/subjects/${enc(id)}/status`, { status, reason });
export const postLater = (entityId: string) => api.post<unknown>('/api/needs_you/later', { kind: 'promote', entity_id: entityId });
export const postUndo = (token: string) => api.post<unknown>(`/api/undo/${enc(token)}`);

/** The asset page's market read (GET /api/subjects/{id}/market, core/internal/api/market.go): figures are null when no
 *  source gave them; change_pct and series are keyed by range and describe the primary metric (price, or TVL for a
 *  protocol). Never written anywhere; cached five minutes in the core. */
export type MarketRange = '24h' | '7d' | '30d' | '90d';
export type MarketPoint = { t: number; v: number };
export type SubjectMarket = {
  subject_id: string; kind: string; family: '' | 'coin' | 'token' | 'protocol' | 'stock'; primary: 'price' | 'tvl';
  source: string; source_url?: string; as_of: string | null;
  price_usd: number | null; change_pct: Partial<Record<MarketRange, number | null>>; market_cap_usd: number | null; fdv_usd: number | null;
  volume_24h_usd: number | null; liquidity_usd: number | null; tvl_usd: number | null; fees_24h_usd: number | null; fees_30d_usd: number | null;
  rank: number | null; ath_usd: number | null; high_52w_usd: number | null; low_52w_usd: number | null; pair?: string; dex?: string;
  description?: string; category?: string; categories?: string[]; chains?: string[];
  series: Partial<Record<MarketRange, MarketPoint[]>>; secondary?: Partial<Record<MarketRange, MarketPoint[]>>; secondary_label?: string;
  ranges: MarketRange[]; covered: Partial<Record<MarketRange, boolean>>; partial: boolean; notes: string[]; cached: boolean; stored_marks: number;
};
/** One safety check in plain words (GET /api/subjects/{id}/finding). */
export type FindCheck = {
  name: string; label: string; tier: 'hard' | 'soft'; state: 'pass' | 'fail' | 'skipped' | 'retry' | 'not_configured';
  says: string; fails: string; value: number | null; source?: string; source_url?: string; reliability?: string; error?: string;
};
export type FindChecks = {
  passed: boolean | null; at: string | null; version?: string; hard: number; hard_passed: number; soft: number; soft_passed: number;
  soft_share: number | null; rows: FindCheck[]; reasons: string[]; holders: number | null; top10_pct: number | null; summary: string;
};
export type FindScout = {
  rating: string; priority: number; score: number; confidence: number; one_line: string; why: string[]; red_flags: string[]; questions: string[];
  category?: string; model?: string; cost_usd: number | null; at: string | null; thesis: string | null;
};
/** Why the mandate found it and what the checks said. labels, reason and the Scout's thesis come from
 *  feat/feeds-labels once merged; until then they are [] and null, and the page hides them. */
export type SubjectFinding = {
  subject_id: string; symbol?: string;
  candidate: {
    id: string; status: string; next: string; feed: string; feeds: string[]; feed_words: string; why: string; first_seen: string; last_seen: string;
    seen_count: number; url?: string; drop_reason?: string; signals: Record<string, number>; reason: string | null; labels: string[] | null;
  } | null;
  checks: FindChecks | null; scout: FindScout | null;
  signoff: { on: boolean; state: 'waiting' | 'rejected' | 'approved' | 'none'; candidate_id?: string; decided_at: string | null; decided_by?: string };
  research: { job_id?: string; job_status?: string; bundle_id?: string; bundle_status?: string; bundle_at: string | null; running: boolean };
  estimate: { usd: number | null; max_usd: number | null; typical: boolean; samples: number; text: string; each: string; partial: boolean; waiting: boolean; sentence?: string };
};
export const getMarket = (id: string) => api.get<SubjectMarket>(`/api/subjects/${enc(id)}/market`);
export const getFinding = (id: string) => api.get<SubjectFinding>(`/api/subjects/${enc(id)}/finding`);
/** GET /api/subjects/{id}/filings (core equity.FilingsView): a stock's company identity as resolved from SEC EDGAR and FMP
 *  and its newest filings, newest first. `error` is a sentence when EDGAR did not answer or has no record. */
export type Filing = { form: string; filed: string; report_date?: string; accession: string; items?: string; description?: string; url: string; index_url: string };
export type StockFilings = { subject_id: string; ticker: string; cik: string; edgar_url: string; legal_name?: string; exchange?: string; mic?: string;
  sector?: string; industry?: string; sic?: string; sic_description?: string; fiscal_year_end?: string; filings: Filing[]; error?: string };
export const getFilings = (id: string) => api.get<StockFilings>(`/api/subjects/${enc(id)}/filings`);
