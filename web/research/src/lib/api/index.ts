/** Hand-typed client over the Go core. Deleted the day orval generates src/lib/api/gen from core/openapi.json. */
import { apiFetch } from './fetch';
import type { AssetPlace } from '#lib/components/place';
export { ApiError } from './fetch';
export { session, untilText } from './session.svelte';

// Legacy routes call api.get without a type argument; the default keeps them compiling until they are rebuilt.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
type Loose = any;
export const api = {
  get: <T = Loose>(path: string) => apiFetch<T>(path),
  post: <T>(path: string, body?: unknown) => apiFetch<T>(path, { method: 'POST', body }),
  put: <T>(path: string, body?: unknown) => apiFetch<T>(path, { method: 'PUT', body }),
};

// Thunks with the names orval will generate; screens import these, never api.* directly.
export const getHealth = () => api.get<Health>('/healthz');
export const listSettings = () => api.get<Setting[]>('/api/settings');
export const putSetting = (key: string, value: unknown) => api.put<Setting>(`/api/settings/${key}`, { value });
export const listJobs = () => api.get<Job[]>('/api/jobs');
export const listProviders = () => api.get<Provider[]>('/api/providers');
export const listSubjects = (page?: { limit: number; offset: number }) => api.get<Subject[]>(page ? `/api/subjects?limit=${page.limit}&offset=${page.offset}` : '/api/subjects');
export const getNeedsYou = () => api.get<NeedsYou>('/api/needs_you');
export const getDigest = (since?: string | null) => api.get<DigestNote>(`/api/digest${since ? `?since=${encodeURIComponent(since)}` : ''}`);
export const search = (q: string) => api.get<{ hits: SearchHit[] }>(`/api/search?q=${encodeURIComponent(q)}&limit=8`);
export const getMoneyHome = () => api.get<MoneyHome>('/api/money/home');
/** GET /api/confirm/stop and /api/confirm/resume: the kill switch dialog's copy, composed server side from the live
 * queue and the ledger, so the dialog names exactly what Stop or Resume will touch. */
export type ConfirmBody = { action: 'stop' | 'resume'; kind: string; title: string; body: string; back_out: string; confirm: string; queued: number; running: number };
export const getConfirm = (action: 'stop' | 'resume') => api.get<ConfirmBody>(`/api/confirm/${action}`);
/** The tracked portfolios (DD6 port) and one portfolio's open positions with live prices. */
export type Portfolio = { id: string; name: string; description: string; open_positions: number };
export type Holding = { subject_id: string; ticker: string; kind: string; qty: number; invested: number; current_price: number | null; price_as_of: string | null; value: number | null; pnl: number | null; pnl_percent: number | null; color?: string };
export const listPortfolios = () => api.get<Portfolio[]>('/api/portfolio/portfolios');
export const listHoldings = (portfolioId: string) => api.get<Holding[]>(`/api/portfolio/holdings?portfolioId=${encodeURIComponent(portfolioId)}`);
/** Kill switch (forms skill rung K): sent only from Stop everything inside the dialog. Resume likewise. */
export const postKill = () => api.post<KillState>('/api/kill');
/** Resume is behind the platform's confirm: the resume dialog's read issues a one use token, sent back with the commit. */
export const postResume = async () => {
  const c = await api.get<{ token?: string }>('/api/confirm/resume');
  return api.post<KillState>('/api/resume', { confirm: c.token });
};
/** Needs you verbs. Promote and Veto are rung 1 (soft state, undo token); Later is rung 0; Release and the budget raise are rung 2. */
export const putSubjectStatus = (id: string, status: 'watchlist' | 'vetoed') => api.put<UndoTicket>(`/api/subjects/${encodeURIComponent(id)}/status`, { status });
export const postUndo = (token: string) => api.post<unknown>(`/api/undo/${encodeURIComponent(token)}`);
export const postLater = (kind: string, entity_id: string) => api.post<unknown>('/api/needs_you/later', { kind, entity_id });
export const releaseProvider = (name: string) => api.put<Provider>(`/api/providers/${encodeURIComponent(name)}`, { release: true });

export type Health = { ok: boolean; db: boolean; time: string };
export type Setting = { key: string; value: unknown; updated_at: string };
export type Provider = { provider: string; available: boolean; reason: string | null; cooldown_until: string | null; usable: boolean; enabled?: boolean };
export type Job = { id: string; kind: string; subject: Record<string, unknown>; priority: number; status: string; attempts: number; created_at: string; started_at: string | null; finished_at: string | null; error: string | null; run_id: string | null };
export type Run = { id: string; job_id: string; status: string; model: string; prompt_version: string; started_at: string; finished_at: string | null; cost_usd: number | null; turns: number | null; error: string | null; tool_calls: number; evidence_rows: number; role?: string; provider?: string; loop?: string };
export type Subject = { id: string; kind: string; chain: string | null; identifier: string | null; name: string | null; url: string | null; status: string; created_at: string; updated_at: string; reports: number; best_score: number | null;
  /** The newest report's own fields (one report, so its score and chance always agree); null with no report. */
  latest_report_id?: string | null; latest_score?: number | null; latest_confidence?: number | null; latest_summary?: string | null; latest_rated_at?: string | null };
export type Report = { id: string; subject_id: string; run_id: string; bundle_id?: string | null; subject?: string; kind?: string; created_at: string; confidence: number | null; score_total: number | null; score_version: string | null; summary: string | null; direction?: string | null; horizon_days?: number | null };
export type Bundle = { id: string; subject_id: string | null; subject: string | null; status: string; budget_usd: number | null; cost_usd: number; started_at: string; finished_at: string | null; error: string | null; runs: number; report_id: string | null };
export type Candidate = { id: string; kind: string | null; chain: string | null; identifier: string; name: string | null; status: string; feeds: string[]; seen_count: number; last_seen: string; gate_passed: boolean | null; priority: number | null };
export type Feed = { feed: string; last_run: string | null; last_ok: string | null; last_error: string | null; events_total: number; calls_total: number };
/** One Needs you row (core decisions(), narration skill kinds promote, release, budget; verbs as rendered, Later third). */
export type Decision = {
  kind: 'promote' | 'release' | 'budget' | 'signoff'; reason: string; number: string; action: string; consequence: string; verbs: string[];
  entity: string; entity_id: string; label?: string; cost?: CostValue | null; at?: string | null; href?: string;
  /** The row's two lines (plain language): the name or "Anthropic is paused" over a short reason; score 0 to 100. */
  title?: string; why?: string; score?: number | null;
};
/** The Home lede, composed by the server: a count, a head ("decisions wait.") and a detail sentence. */
export type Lede = { count: number; head: string; detail: string };
export type NextExpected = { kind: 'feed_check' | 'scout_sweep' | 'bundle_finish' | 'cooldown_end' | 'budget_reset' | 'daily_summary'; at: string; subject?: string; provider?: string };
/** GET /api/needs_you is an object (empty states skill). */
export type NeedsYou = {
  rows: Decision[]; running_bundles: number; first_run: boolean;
  last_decision: { verb: string; subject: string; at: string; sentence: string } | null; next_expected: NextExpected | null;
  lede?: Lede;
  /** The operator's own jobs that wait because every AI service they may use is at its own cap or off (13 Oct 2026). */
  service_wait?: { count: number; sentence: string; pill: string; fix: string; until?: string; kinds: Record<string, number> } | null;
};
/** A ledger aggregate as the tooltips skill reads it, or a bare decimal or formatted figure. */
export type CostAggregate = { cost_usd: string | null; calls?: number; unpriced_calls?: number; price_table_versions?: string[]; scope?: string; provider?: string };
export type CostValue = string | CostAggregate;
export type NoteRow = { seq?: number; sentence: string; cost?: CostValue | null; unread?: boolean };
/** GET /api/digest: the reconciled Note (narration skill), plus the tiles the index's open decision proposes. */
export type DigestNote = {
  label: string; headline: string; quiet: boolean; sentences: (NoteRow | string)[]; footer?: { text: string; href: string }[];
  mark?: { line: number; text: string } | null; link?: { line: number; text: string; href: string } | null;
  tiles?: { runs: number | null; verdicts: number | null } | null;
  /** Since the read marker: new finds looked at, screened, researched, spend, open decisions. */
  counts?: { candidates: number; scouted: number; researched: number; spent_usd: number; needs_you: number };
};
/** GET /api/money/home (cost ledger skill): amounts as 8-digit decimal strings. */
export type MoneyHome = {
  spent_today: string; budget_today: string | null; unpriced_calls_today: number; estimated: boolean;
  reported_today: string | null; reported_covers: string[]; checked_at: string | null; delta: string | null;
};
export type KillState = { kill_switch: boolean; at?: string };
/** A held Watch also answers `list`: the Mandate picks list the coin lands on when the window closes (core 0026), whether it
 *  was there already, and the price noted for it. */
export type PickNote = { id: string; name: string; already_on: boolean; entry_price: number | null; entry_source?: string };
export type UndoTicket = { undo_token?: string; undo_ms?: number; undo_until?: string; list?: PickNote };
/** The Watch toast: "Watching X, added to Mandate picks." (or "already on" when it was), one sentence for every place Watch is. */
export const watchedWords = (name: string, t: UndoTicket | null | undefined) =>
  !t?.list ? `Watching ${name}.` : t.list.already_on ? `Watching ${name}, already on ${t.list.name}.` : `Watching ${name}, added to ${t.list.name}.`;
export type SearchHit = { kind: 'subject' | 'bundle' | 'run' | 'candidate'; id: string; label: string; subject: string; status: string; detail: string; href: string };

/** GET /api/pulse: activity per hour (oldest first, every hour present) and per UTC day for the sparklines. */
export type PulseHour = { at: string; found: number; screened: number; researched: number; errors: number };
export type PulseDay = { day: string; spent_usd: string; sessions: number; ratings: number };
export const getPulse = (hours = 24, days = 14) => api.get<{ hours: PulseHour[]; days: PulseDay[] }>(`/api/pulse?hours=${hours}&days=${days}`);
/** A subject's latest report: the thesis (summary), the case against and the evidence behind it. */
export type ReportListItem = { id: string; subject_id: string; subject: string; score_total: number | null; confidence: number | null; summary: string; created_at: string };
/** One evidence row as the case panel reads it from GET /api/reports/{id}. */
export type CaseEvidence = { id: number; claim: string; component?: string; reliability?: string; source_type?: string; source_url?: string; supports?: boolean | null };
export type ReportDetail = { report: { summary?: string; counter_thesis?: string; confidence?: number; score_total?: number }; evidence: CaseEvidence[] };
export const listReportsFor = (subjectId: string) => api.get<ReportListItem[]>(`/api/reports?subject_id=${encodeURIComponent(subjectId)}`);
export const getReport = (id: string) => api.get<ReportDetail>(`/api/reports/${encodeURIComponent(id)}`);

// Money and Settings (console revamp, 11 Oct 2026). Amounts from the ledger are 8-digit decimal strings.
/** GET /api/money/summary?from=&to= (cost ledger skill): runs, spend and the averages; a division by zero is null. */
export type MoneySummary = { from: string; to: string; runs: number; spent: string; avg_cost_per_run: string | null; subjects: number; avg_per_subject: string | null; spent_this_bundle: { bundle_id: string; cost_usd: string; runs: number } | null };
export type LedgerTokens = { uncached_input: number | null; cache_write: number | null; cache_read: number | null; output: number | null; thoughts: number | null; web_searches: number | null };
/** One GET /api/money/ledger row: the group keys that were asked for, then the sums. */
export type LedgerRow = { day?: string; kind?: string; provider?: string; model?: string; subject?: string | null; subject_name?: string | null; run?: string | null; bundle?: string | null; cost_usd: string; calls: number; runs: number; unpriced_calls: number; tokens: LedgerTokens };
export type LedgerResponse = { from: string; to: string; group_by: string[]; rows: LedgerRow[] };
/** One GET /api/money/reconciliation row per AI service and UTC day; `status` is the ledger's exact word. */
export type ReconRow = { provider: string; day_utc: string; metered: string; reported: string | null; delta: string | null; status: string; method: string; method_note: string; as_of: string | null; currency: string | null; tolerance: string; estimated: boolean; causes: string[]; calls: number; unpriced_calls: number; unversioned_rows: number; inbox: boolean };
export type ReconResponse = { from: string; to: string; rows: ReconRow[]; last_failure: Record<string, string>; methods: Record<string, string> };
export const getMoneySummary = (from: string, to: string) => api.get<MoneySummary>(`/api/money/summary?from=${from}&to=${to}`);
export const getLedger = (groupBy: string, from: string, to: string) => api.get<LedgerResponse>(`/api/money/ledger?group_by=${groupBy}&from=${from}&to=${to}`);
export const getReconciliation = (from: string, to: string) => api.get<ReconResponse>(`/api/money/reconciliation?from=${from}&to=${to}`);
/** Portfolio history and analytics (DD6 port); numbers are floats from the portfolio service, not ledger strings. */
export type PortfolioPoint = { date: string; invested: number; value: number; pnl: number; pnlPercent: number; assets?: AssetDay[]; unlogged?: { value: number; invested: number } };
/** One holding's share of a day (history read with by=asset): pricedOn is the day of the mark used, earlier than the
 *  point's day when the last price was carried forward. Absent on a day that held nothing. `unlogged` on a point is
 *  the part of a stored snapshot the position log does not explain; the rows and it add up to the point. */
export type AssetDay = { subjectId: string; ticker: string; assetClass: string; qty: number; price: number; pricedOn: string; value: number; invested: number };
export type PortfolioAnalytics = { totals: { value: number; invested: number; unrealized_pnl: number; realized_pnl: number; pnl_percent: number }; closed_positions?: { ticker: string; realized: number; last_change: string }[] };
export const getPortfolioHistory = (portfolioId: string) => api.get<PortfolioPoint[]>(`/api/portfolio/history?portfolioId=${encodeURIComponent(portfolioId)}`);
export const getPortfolioAnalytics = (portfolioId: string) => api.get<PortfolioAnalytics>(`/api/portfolio/analytics?portfolioId=${encodeURIComponent(portfolioId)}`);
/** GET /api/trading/profit: the paper trader's result per UTC day in SOL. */
export type TradingProfit = { mode: string; today_sol: number; daily_loss_cap_sol: number; days: { day: string; pnl_sol: number }[] };
export const getTradingProfit = () => api.get<TradingProfit>('/api/trading/profit');
/** GET /api/settings/policy: which AI does each job, in order, with each AI service's state and key. */
/** One row of a step's list; off: turned off for this step (never used, and its service stays out of the step's automatic fallback). */
export type PolicyEntry = { provider: string; model: string; tier: string; off?: boolean };
export type PolicyTask = { task: string; entries: PolicyEntry[] };
export type PolicyProvider = { provider: string; usable: boolean; available: boolean; reason: string; cooldown_until: string | null; key: 'mounted' | 'seen' | 'missing' | 'unknown'; last_call: string | null; enabled?: boolean; state?: string };
export type PolicyBody = { source: 'database' | 'settings' | 'file' | 'none'; version?: { id: number; created_at: string; note: string | null; author: string; source: string }; file: string; file_error: string; updated_at: string | null; tasks: PolicyTask[]; providers: PolicyProvider[]; tier_share: Record<string, number> };
export const getPolicy = () => api.get<PolicyBody>('/api/settings/policy');
/** GET /api/settings/prompts: one row per role and instructions version. */
export type PromptRow = { role: string; version: string; runs: number; first_used: string; last_used: string; failed: number; cost_usd: string; models: string[] | null };
export const getPrompts = () => api.get<PromptRow[]>('/api/settings/prompts');
/** The price list in force (cost ledger skill); the Danger Zone names its version as the typed token. */
export const getPricesCurrent = () => api.get<{ version: string; verified_on: string }>('/api/prices/current');
/** Danger Zone (forms skill rung 4): stamp the current price list on every call with no price yet; cannot be undone. */
export const postPriceUnpriced = () => api.post<{ version: string; visited: number; priced: number }>('/api/money/price_unpriced');
/** Danger Zone: delete a tracked portfolio and its log; cannot be undone. */
export const deletePortfolio = (id: string) => apiFetch<unknown>(`/api/portfolio/portfolios/${encodeURIComponent(id)}`, { method: 'DELETE' });
// Activity (revamp/activity): GET /api/activity, one read of what the mandate is doing now (core/internal/api/activity.go).
export type ActivityJob = { id: string; kind: string; subject: string; created_at: string; attempts: number; not_before?: string; raw?: string };
/** state service: every AI service the kind may use is at its own cap or off; detail is the whole sentence. */
export type QueueGroup = { state: 'held' | 'budget' | 'service' | 'waiting' | 'retrying' | 'interrupted' | 'queued'; kind: string; label: string; sentence: string; detail?: string; count: number; oldest: string; next_try?: string | null; jobs: ActivityJob[] };
export type ActivitySession = {
  job_id: string; kind: string; label: string; subject: string; doing?: string; started_at: string; run_id?: string; bundle_id?: string; role?: string;
  model?: string; provider?: string; steps: number; actions: number; last_tool?: string; last_at?: string | null; cost_usd: string; unpriced: number;
};
export type ActivityService = {
  provider: string; name: string; state: 'usable' | 'paused' | 'no_key'; word: string; cause: string; fix: string; sentence: string; code?: number; raw?: string;
  since?: string | null; resumes_at?: string | null; waiting: number; pauses_today: number; calls_today: number; spent_today: string;
};
export type FailureGroup = { source: 'job' | 'session'; kind: string; cause: string; fix: string; sentence: string; count: number; first: string; last: string; subjects: string[]; raw: string; code?: number; times?: string[] };
export type TickerItem = { kind: 'rated' | 'passed'; name: string; score?: number | null; word?: string; at: string };
export type Activity = {
  now: string; stopped: boolean; lede: Lede; running: ActivitySession[];
  queue: { running: number; waiting: number; retrying: number; queued: number; interrupted?: number; groups: QueueGroup[] };
  services: ActivityService[]; failures: { window: string; total: number; groups: FailureGroup[] };
  today: { done: Record<string, number>; failed: number; sessions: number; passed: number; rejected: number; rated: number; ticker: TickerItem[] };
  next_expected: NextExpected | null;
  /** The last week's finished and failed AI sessions, newest first (absent from a core older than the stage). */
  recent?: RecentSession[];
};
export const getActivity = () => api.get<Activity>('/api/activity');
/** GET /api/tape: narrated rows, oldest first, bursts collapsed server side (narration skill). */
export type TapeRow = {
  seq?: number; actor: string; verb: string; sentence: string; detail?: string; cost: string; duration: string; at: string; end?: string;
  unread: boolean; burst: number; rows?: TapeRow[]; entity?: string; entity_id?: string; error: boolean;
};
export type Tape = { since: string; rows: TapeRow[]; enum_version: string };
export const getTape = (opts: { since?: string | null; until?: string | null; tab?: 'priority' | null } = {}) => {
  const q = new URLSearchParams();
  if (opts.since) q.set('since', opts.since);
  if (opts.until) q.set('until', opts.until);
  if (opts.tab) q.set('tab', opts.tab);
  const s = q.toString();
  return api.get<Tape>(`/api/tape${s ? `?${s}` : ''}`);
};
export type ReadMarker = { at: string | null; cap_days: number; set: boolean };
export const getReadMarker = () => api.get<ReadMarker>('/api/read_marker');
export const putReadMarker = (at: string) => api.put<ReadMarker>('/api/read-marker', { at });
export const pauseProvider = (name: string, minutes: number) => api.put<Provider>(`/api/providers/${encodeURIComponent(name)}`, { available: false, reason: 'paused from the console', cooldown_minutes: minutes });
/** GET /api/runs/{id}: one AI session with its steps (tool calls) and evidence; the Activity stage's terminal. */
export type ToolCall = { id: number; ts: string; tool: string; input: unknown };
export type RunDetail = { run: { id: string; job_id: string; status: string; model: string; started_at: string; finished_at: string | null; cost_usd: number | string | null; turns: number | null; error: string | null }; tool_calls: ToolCall[]; evidence: unknown[] };
export const getRun = (id: string) => api.get<RunDetail>(`/api/runs/${encodeURIComponent(id)}`);
export type RecentSession = {
  run_id: string; job_id?: string; bundle_id?: string; kind: string; role?: string; who: string; subject: string; model: string; provider?: string; status: string;
  started_at: string; finished_at?: string | null; steps: number; actions: number; cost_usd: string; unpriced: number; cause?: string; fix?: string; raw?: string;
};
// Research area (revamp/research): the lists behind /research, /assets, /ideas, /deep-dives, /runs, /evidence.
export type CandidateSignals = { tvl_usd?: number; tvl_change_7d_pct?: number; boost_amount?: number; listed_at?: number };
export type CandidateFull = Candidate & { first_seen?: string; gate_at?: string | null; gate_version?: string | null; picked_at?: string | null; scouted_at?: string | null; subject_id?: string | null; symbol?: string | null; url?: string | null; signals?: CandidateSignals | null };
export type Evidence = { id: number; run_id: string; component?: string | null; claim: string; excerpt: string | null; supports: boolean; reliability: string | null; source_url: string | null; source_type?: string | null; created_at: string; retrieved_at?: string | null; subject: { name?: string; identifier?: string; kind?: string; chain?: string; candidate_id?: string } | null };
export type GateThresholds = { version: string; min_liquidity_usd?: number; min_pair_age_days?: number; min_holders?: number; min_tvl_usd?: number; max_tvl_drop_7d_pct?: number; min_market_cap_usd?: number; max_market_cap_usd?: number; soft_pass_share?: number } & Record<string, unknown>;
export const listCandidates = () => api.get<CandidateFull[]>('/api/candidates');
export const listFeeds = () => api.get<Feed[]>('/api/feeds');
export const listBundles = () => api.get<Bundle[]>('/api/bundles');
export const listRuns = () => api.get<Run[]>('/api/runs');
export const listEvidence = () => api.get<Evidence[]>('/api/evidence');
export const listReports = () => api.get<Report[]>('/api/reports');
export const getGateThresholds = () => api.get<GateThresholds>('/api/gate/thresholds');
export const regateCandidate = (id: string) => api.post<unknown>(`/api/candidates/${encodeURIComponent(id)}/gate`);
export const queueDeepDive = (subject: { kind: string; chain: string | null; identifier: string; name: string | null }) => api.post<Job>('/api/jobs', { subject, priority: 2 });
/** GET /api/research/counts: true totals behind the capped research lists (core/internal/api/research.go). */
export type ResearchCounts = {
  subjects: number; subjects_by_status: Record<string, number>; candidates: number; candidates_by_status: Record<string, number>;
  evidence: number; evidence_for: number; evidence_by_reliability: Record<string, number>; runs: number; runs_failed: number; runs_code: number;
  bundles: number; bundles_by_status: Record<string, number>;
  /** Finds waiting for sign-off before their deep dive (0032); absent on an older core. */
  signoff?: number;
};
export const getResearchCounts = () => api.get<ResearchCounts>('/api/research/counts');

/**
 * The Portfolio screen (migrate/portfolio): the paper book's full read and write surface over
 * core/internal/portfolio/api.go. Quantity first: every change is a new log line priced by the server (live unless a
 * price is given); notes, the operator's thesis, the exit ladder and the broken-thesis stamp are the only edits in
 * place. Paper only: none of these move real money.
 */
export type Rung = { label: string; price: number; sell: string };
export type PortfolioHolding = Holding & {
  asset_type: 'crypto' | 'stock' | 'fx' | 'cash'; avg_price: number; realized_pnl: number; note: string; last_change: string;
  moon_target: number; moon_progress: number; potential_value: number; efficiency: number; thesis_text: string;
  invalidation_price: string; invalidated: boolean; exit_ladder: Rung[] | null; subject_status: string;
  /** The position's locked trade thesis (core/internal/portfolio/locks.go), or null: "No thesis locked". */
  trade_thesis?: import('#lib/screens/portfolio/trade').TradeLock | null;
  /** Where a crypto position lives, and why its price is missing or out of date (core/internal/portfolio chains.go). */
  place?: AssetPlace | null; price_why?: string;
};
export type LogEntry = { id: number; portfolio_id: string; subject_id: string; ticker?: string; qty_total: number; qty_delta: number; price_used: number | null; value_delta: number | null; source: string; note: string; ts: string };
export type ClosedPosition = { subject_id: string; ticker: string; realized: number; closed: boolean; asset_type: string; last_change: string };
export type BookAnalytics = {
  totals: { value: number; invested: number; unrealized_pnl: number; realized_pnl: number; pnl_percent: number; potential_value: number };
  by_class: Record<string, { invested: number; value: number; count: number }>;
  risk: { concentration: number; diversification_score: number; sharpe: number; volatility: number; avg_efficiency: number };
  best: PortfolioHolding | null; worst: PortfolioHolding | null; closed_positions: ClosedPosition[] | null;
  correlation: { ticker1: string; ticker2: string; correlation: number }[] | null; holdings: PortfolioHolding[];
};
export type PriceStatus = { isRefreshing: boolean; lastRefresh: string | null; canRefresh: boolean; secondsUntilNext: number; intervalSeconds: number; lastRefreshResult?: { requested: number; updated: number; errors: string[] | null; timestamp: string } | null };
export type BookAsset = { subject_id: string; ticker: string; kind: string; asset_type: string; identifier: string; status: string; invalidated: boolean; meta: Record<string, unknown> | null };
export type PricePoint = { price_value: number; liquidity_usd: number | null; source: string; timestamp: string };
export type ThesisNote = { thesis_text: string; ts?: string; timestamp?: string; created_at?: string };
export type ThesisSummary = { id: string; subject_id: string; portfolio_id: string | null; version: number; status: string; stance: string; conviction: number; horizon_months: number; headline: string; confidence: string; created_at: string; ticker: string; predicates: number; tripping: number; breached: number };
/** POST /api/portfolio/holdings: a new total (qty_total) or a change (qty_delta), priced live unless price_override. */
export type LogChange = { portfolio_id: string; ticker?: string; subject_id?: string; asset_type?: string; coingecko_id?: string; qty_total?: number; qty_delta?: number; price_override?: number; note?: string };
export type LogChangeResult = {
  entry: LogEntry; ticker: string; price_source: string; price_as_of: string | null; opened: boolean; exited: boolean;
  /** The trade thesis locked as the position opened, and the warning its thesis gave at entry. */
  lock_id?: string; entry_warning?: import('#lib/screens/portfolio/trade').EntryWarning | null;
};
const pq = (pid: string) => `portfolioId=${encodeURIComponent(pid)}`;
const seg = (s: string) => encodeURIComponent(s);
export const listBookHoldings = (pid: string) => api.get<PortfolioHolding[]>(`/api/portfolio/holdings?${pq(pid)}`);
export const getBookAnalytics = (pid: string) => api.get<BookAnalytics>(`/api/portfolio/analytics?${pq(pid)}`);
export const getBookHistory = (pid: string, lens = 'ALL', byAsset = false) => api.get<PortfolioPoint[]>(`/api/portfolio/history?${pq(pid)}${lens === 'ALL' ? '' : `&assetType=${seg(lens)}`}${byAsset ? '&by=asset' : ''}`);
export const listBookLog = (pid: string) => api.get<LogEntry[]>(`/api/portfolio/log?${pq(pid)}`);
export const listPositionLog = (pid: string, subject: string) => api.get<LogEntry[]>(`/api/portfolio/holdings/${seg(subject)}/log?${pq(pid)}`);
export const getPriceStatus = () => api.get<PriceStatus>('/api/portfolio/prices/status');
export const listBookAssets = () => api.get<BookAsset[]>('/api/portfolio/assets');
export const getPriceHistory = (subject: string) => api.get<PricePoint[]>(`/api/portfolio/price-history/${seg(subject)}`);
export const getThesisNotes = (subject: string) => api.get<ThesisNote[]>(`/api/portfolio/assets/${seg(subject)}/thesis-history`);
export const listTheses = (subject: string, pid: string) => api.get<ThesisSummary[]>(`/api/thesis?subject=${seg(subject)}&portfolio=${seg(pid)}`);
export const postLogChange = (body: LogChange) => api.post<LogChangeResult>('/api/portfolio/holdings', body);
export const putPositionNote = (pid: string, subject: string, note: string) => api.put<unknown>(`/api/portfolio/holdings/${seg(subject)}/note?${pq(pid)}`, { note });
export const putLogNote = (id: number, note: string) => api.put<unknown>(`/api/portfolio/log/${id}/note`, { note });
export const deleteLogEntry = (id: number) => apiFetch<unknown>(`/api/portfolio/log/${id}`, { method: 'DELETE' });
export const deletePosition = (pid: string, subject: string) => apiFetch<{ removed_entries: number }>(`/api/portfolio/holdings/${seg(subject)}?${pq(pid)}`, { method: 'DELETE' });
export const postThesisText = (subject: string, text: string) => api.post<unknown>(`/api/portfolio/assets/${seg(subject)}/thesis`, { thesis_text: text });
export const postInvalidation = (subject: string, broken: boolean) => api.post<unknown>(`/api/portfolio/assets/${seg(subject)}/invalidation`, { state: broken ? 1 : 0 });
export const postExitLadder = (subject: string, ladder: Rung[]) => api.post<unknown>(`/api/portfolio/assets/${seg(subject)}/exit-ladder`, { exit_ladder: ladder });
export const postPriceRefresh = () => api.post<{ cached?: boolean; message?: string; success?: boolean }>('/api/portfolio/prices/refresh');
export const createPortfolio = (name: string) => api.post<Portfolio>('/api/portfolio/portfolios', { name, description: '' });

// Reliability (M3): GET /api/ops/backup, the nightly backup's status as the core reads it (core/internal/api/ops.go).
export type BackupStatus = {
  present: boolean; ok: boolean; stale: boolean; finished_at?: string; total_bytes?: number; age_seconds?: number; kept?: number; error?: string; note?: string;
};
export const getBackup = () => api.get<BackupStatus>('/api/ops/backup');
