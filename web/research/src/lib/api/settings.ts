/** The settings API (core/internal/settings, migration 0016): every write is validated on the server, answers
 *  { audit_id, value } and lands in the history, so Undo is a revert of that audit id. Money is a decimal string. */
import { apiFetch } from './fetch';

const get = <T>(p: string) => apiFetch<T>(p);
const put = <T>(p: string, body: unknown) => apiFetch<T>(p, { method: 'PUT', body });
const post = <T>(p: string, body?: unknown) => apiFetch<T>(p, { method: 'POST', body: body ?? {} });

export type Written<T> = { audit_id: number; value: T };

/** One AI service card (GET /api/settings/providers). The key is presence only, never the key. */
export type ServiceState = 'usable' | 'off' | 'cooldown' | 'over_cap' | 'no_key';
export type ServiceCard = {
  provider: string; name: string; enabled: boolean; daily_cap_usd: string | null; monthly_cap_usd: string | null; max_concurrent: number | null;
  preferred_model: string | null; note: string | null; usable: boolean; state: ServiceState; why: string; cooldown_until: string | null;
  key: 'present' | 'missing' | 'unknown'; key_reported_by: string; last_success: string | null; last_error: string | null; last_error_at: string | null;
  spent_today: string; spent_month: string; credit: { available: boolean; balances: { currency: string; total: string; granted: string; topped_up: string }[] } | null;
  credit_at: string | null; catalog_checked_at: string | null; catalog_ok_at: string | null; catalog_error: string | null; models: number; cap_left: string | null;
};
export type ServiceInput = { enabled?: boolean; daily_cap_usd?: string; clear_daily_cap?: boolean; monthly_cap_usd?: string; clear_monthly_cap?: boolean;
  max_concurrent?: number; clear_max_concurrent?: boolean; preferred_model?: string; note?: string; reason?: string };
export const listServices = () => get<ServiceCard[]>('/api/settings/providers');
/** The sentence for every service off (core settings.NoAI); the write answers it in `note` when it happens. */
export const NO_AI = 'No AI service is on: AI jobs wait in the queue and nothing is spent until you turn one back on.';
export const putService = (id: string, body: ServiceInput) => put<Written<unknown> & { all_off?: boolean; note?: string }>(`/api/settings/providers/${encodeURIComponent(id)}`, body);

/** The model catalog (GET /api/settings/catalog). */
export type Rates = { uncached_input: string | null; output: string | null; cache_read: string | null; cache_write_5m?: string | null; cache_write_1h?: string | null };
export type ModelPrice = { id: number; provider: string; model: string; tier: string; input_per_m: string | null; output_per_m: string | null; cache_write_per_m: string | null;
  cache_read_per_m: string | null; web_search_per_1000: string | null; tiers: Record<string, Rates>; effective_from: string; note: string | null; author: string };
export type CatalogModel = { provider: string; model: string; display_name: string | null; line: string | null; max_input_tokens: number | null; max_output_tokens: number | null;
  capabilities: Record<string, unknown>; lifecycle: 'active' | 'deprecated' | 'retired'; deprecated_at: string | null; retires_at: string | null; first_seen: string; last_seen: string;
  source: 'api' | 'manual'; listed: boolean; price: ModelPrice | null; new: boolean; retiring_soon: boolean; usable: boolean; why?: string; in_policy: string[] };
export type TaskInfo = { task: string; label: string; help: string; runners: string[]; needs: string[] | null };
export type Catalog = { models: CatalogModel[]; seen_at: string | null; new: number; retiring_soon: number; providers: ServiceCard[]; tasks: TaskInfo[] };
export type RefreshResult = { provider: string; ok: boolean; models: number; new: number; gone: number; error?: string; skipped?: string };
export const getCatalog = () => get<Catalog>('/api/settings/catalog');
export const refreshCatalog = (provider?: string) => post<{ results: RefreshResult[] }>(`/api/settings/catalog/refresh${provider ? `?provider=${encodeURIComponent(provider)}` : ''}`);
export const markCatalogSeen = () => post<{ seen_at: string }>('/api/settings/catalog/seen');
export type PriceInput = { tiers?: Record<string, Rates>; input_per_m?: string; output_per_m?: string; cache_read_per_m?: string; cache_write_per_m?: string; note?: string };
export const putPrice = (provider: string, model: string, body: PriceInput) => put<Written<ModelPrice>>(`/api/settings/prices/${encodeURIComponent(provider)}/${encodeURIComponent(model)}`, body);

/** Which AI does each job: the stored array form, the resolved answer per job, previews and bulk proposals. */
export type Entry = { provider: string; model: string; tier: string; off?: boolean; auto?: boolean };
/** One row of a step's effective chain now (the step's own rows, then the automatic fallback's, auto set): runs, ready,
 *  or why it is passed over (off, row_off, over_cap, cooldown, no_key, busy, no_price, tier, no_runner). */
export type ChainLink = Entry & { name: string; state: string; reason: string };
export type PolicyJob = { task: string; entries: Entry[] };
export type Problem = { task: string; index: number; message: string };
export type Resolved = { task: string; label: string; chosen: Entry | null; index: number; skipped: { entry: Entry; reason: string; code: string }[];
  sentence: string; estimate: { usd: string; per: string; sessions_sized_on: number } | null; waiting: boolean;
  /** The effective chain (13 Oct 2026) and, per service that cannot do this step, why. Absent from an older core. */
  chain?: ChainLink[]; cannot?: Record<string, string> };
export type Preview = { policy: PolicyJob[]; problems: Problem[]; valid: boolean; jobs: Resolved[] };
/** Median tokens of each job's sessions over 30 days (GET /api/settings/policy/sizes), to price any model for it. */
export type JobSize = { task: string; label: string; per: string; sessions_per_job: number; runs: number; uncached_input: number; cache_read: number; cache_write: number; output: number };
export const getSizes = () => get<JobSize[]>('/api/settings/policy/sizes');
export const getResolved = () => get<{ version: number; share_left: number; jobs: Resolved[] }>('/api/settings/policy/resolved');
export const putPolicy = (policy: PolicyJob[], note = '') => put<Written<{ id: number }>>('/api/settings/policy', { policy, note });
export const previewPolicy = (policy: PolicyJob[]) => post<Preview>('/api/settings/policy/preview', { policy });
export type Bulk = { action: 'switch'; from_provider: string; from_model: string; to_provider: string; to_model: string } | { action: 'cheapest' } | { action: 'preset'; preset: string };
export const bulkPolicy = (b: Bulk) => post<Preview>('/api/settings/policy/bulk', b);

/** Budgets and spend under the budget day (GET /api/settings/budgets). */
export type Budgets = { daily_usd: string; monthly_usd: string | null; per_session_usd: string; per_bundle_usd: string; tier_deep_share: string; tier_standard_share: string;
  at_cap: 'wait' | 'stop'; warn_percents: number[] };
export type Spend = { today: string; month: string; today_by_provider: Record<string, string>; month_by_provider: Record<string, string>; unpriced_calls_today: number; budget_day: string; time_zone: string };
export type BudgetsInput = Partial<Omit<Budgets, 'monthly_usd'>> & { monthly_usd?: string; clear_monthly?: boolean; reason?: string };
export const getBudgets = () => get<{ budgets: Budgets; spend: Spend }>('/api/settings/budgets');
export const putBudgets = (b: BudgetsInput) => put<Written<Budgets>>('/api/settings/budgets', b);

/** Every other knob, grouped by section (GET /api/settings/knobs). */
export type KnobKind = 'number' | 'integer' | 'boolean' | 'text' | 'choice' | 'list' | 'time' | 'json';
export type Knob = { key: string; section: string; label: string; help: string; kind: KnobKind; default: unknown; min?: number; max?: number; unit?: string;
  options?: { value: string; label: string }[]; optional?: boolean; min_items?: number; read_by: string; money?: boolean; env?: string;
  value: unknown; is_default: boolean; updated_at: string | null };
export type KnobSection = { id: string; title: string; knobs: Knob[] };
export const getKnobs = () => get<{ sections: KnobSection[] }>('/api/settings/knobs');
export const putKnob = (key: string, value: unknown) => put<Written<unknown>>(`/api/settings/knobs/${encodeURIComponent(key)}`, { value });

/** History and revert. */
export type Change = { id: number; area: string; key: string; label: string; old_value: unknown; new_value: unknown; actor: string; reason: string | null;
  reverted_from: number | null; reverted_by: number | null; at: string; can_revert: boolean };
export const getHistory = (limit = 50) => get<Change[]>(`/api/settings/history?limit=${limit}`);
export const revertChange = (id: number) => post<{ audit_id: number; reverted_from: number }>(`/api/settings/history/${id}/revert`);

/** The safety screen (gate thresholds) with presets and a preview over last week's finds. */
export type Thresholds = Record<string, number | string | string[]> & { version: string; blocklist: string[] | null };
export type GateBody = { thresholds: Thresholds; defaults: Thresholds; custom: boolean; presets: Record<string, Thresholds> };
export type GatePreview = { days: number; total: number; passed_before: number; passed_after: number; sentence: string };
export const getGate = () => get<GateBody>('/api/settings/gate');
export const putGate = (b: { thresholds?: Record<string, number | string | string[]>; preset?: string }) => put<Written<Thresholds>>('/api/settings/gate', b);
export const previewGate = (b: { thresholds?: Record<string, number | string | string[]>; preset?: string }) => post<GatePreview>('/api/settings/gate/preview', b);

/** Paper trading rules and the halt. Paper versus live is not a setting. */
export type TradingBody = { policy: { id: string; version: string; params: Record<string, unknown>; mode: 'paper' | 'live'; created_at: string }; halt: boolean; defaults: Record<string, unknown>; mode_note: string };
export const getTrading = () => get<TradingBody>('/api/settings/trading');
export const putTrading = (b: { params?: Record<string, unknown>; halt?: boolean; reason?: string }) => put<Written<unknown>>('/api/settings/trading', b);

/** The research team: each researcher's file defaults beside the overrides. */
export type Agent = { name: string; role: string; agent_version: string; runner: string; task_class: string; max_turns: number; budget_share: number; wall_seconds: number;
  reported_at: string; switchable: boolean; on: boolean };
export type Team = { agents: Agent[]; overrides: Record<string, { budget_share?: number; max_turns?: number; wall_seconds?: number }>; roles: string[]; note: string };
export const getTeam = () => get<Team>('/api/settings/research-team');

/** A metered key's credits (CoinMarketCap): used today and this month, the month's limit, the day's ceiling and the reserve kept for the scheduled price check. */
export type Credits = { today: number; month: number; month_limit: number; day_ceiling: number; day_reserve: number; key_info_at?: string };
/** Outside services: status only, never the secret. */
/** What the CoinMarketCap plan probe learned of one endpoint: allowed (answered), refused (not on the plan, no credit spent) or not known yet. */
export type EndpointAccess = { endpoint: string; label: string; path: string; allowed: boolean | null; http_status: number | null; error_code: number | null; detail?: string; credits: number; probed_at: string };
/** One job's CoinMarketCap credits this month, and today. */
export type JobCredits = { job: string; credits: number; calls: number; today: number };
export type Connection = { name: string; label: string; present: boolean | null; detail?: string; advice?: string; last_success: string | null; last_error: string | null; last_error_at: string | null; credits?: Credits; endpoints?: EndpointAccess[]; jobs?: JobCredits[] };
export const getConnections = () => get<{ connections: Connection[]; last_backup: string | null; backup_note: string }>('/api/settings/connections');
export const exportUrl = '/api/settings/export';
