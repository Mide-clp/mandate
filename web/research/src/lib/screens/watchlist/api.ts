/**
 * Thunks and types for the Watchlists screen over the endpoints the Go core already serves
 * (core/internal/portfolio/watchlists.go, api.go, thesis_api.go and core/internal/alerts/api.go). Kept beside the
 * screen, as detail/api.ts is, so parallel branches never edit the same lines of src/lib/api/index.ts; the names
 * follow orval's. Writes go through apiFetch, so they carry the bearer token like every other write.
 */
import type { AssetPlace } from '#lib/components/place';
import { api } from '#lib/api';
import { apiFetch } from '#lib/api/fetch';

/** GET /api/watchlists: every list with its item count, the mandate list first. */
export type Watchlist = { id: string; owner: 'user' | 'mandate' | string; name: string; created_at: string; items: number; legacy_id?: number;
  /** The switch "Research coins I add to this list" (off by default). */
  research_on_add?: boolean;
  /** portfolio_ideas on the mandate's second list, the daily portfolio review's similar assets. */
  purpose?: string };
/** A Portfolio ideas row's idea (core portfolio.ItemIdea): the position it is similar to, why in code, and the AI's one
 *  line on why it fits next to it (empty until the day's idea_lines job runs). */
export type ItemIdea = { id: string; source_subject_id: string; source_ticker: string; sources: string[]; reason: string; why_line?: string; score: number; market: string; last_seen_at: string };
/** A card's research: its newest deep dive (an open one first) and newest report (core portfolio.ItemResearch). */
export type ResearchStage = 'none' | 'queued' | 'waiting' | 'researching' | 'testing' | 'writing' | 'done' | 'failed';
/** place: the deep dive's place in the line while it is queued ("4th in line, about 30 minutes"), from the core's queue. */
export type ItemResearch = { job_id?: string; stage: ResearchStage; queued_at?: string | null; finished_at?: string | null; error?: string; place?: string;
  report_id?: string; report_at?: string | null; score: number | null; value_word?: string };
/** GET /api/watchlists/{id}/items: one row joined to its subject, newest first. `asset_type` is the legacy word:
 *  crypto (a token by contract address), coin (a CoinGecko id), stock. */
export type WatchItem = {
  id: string; watchlist_id: string; subject_id: string; kind: string; asset_type: string; chain: string; identifier: string;
  symbol: string; name: string; subject_status: string; entry_price: number | null; entry_price_at: string | null;
  added_at: string; added_by: string; note: string; promoted_at: string | null;
  /** Set while the coin is rejected or dropped: it stays on the list, marked, with its entry price. `rejected_by` is "you"
   *  or the part of the mandate that dropped it. */
  rejected_at?: string | null; rejected_by?: string;
  research?: ItemResearch | null; research_note?: string;
  /** The asset's labels in chip order (Meme, Protocol, ...); the feeds that found it (empty when added by hand); its themes
   *  (empty until the theme work lands). The page groups by these. */
  labels?: string[]; sources?: string[]; themes?: string[];
  /** A stock's identity once the core resolved it (SEC EDGAR and FMP): its exchange, sector, industry and SIC words. `chain`
   *  holds the listing's MIC (XNAS) for a stock. */
  exchange?: string; sector?: string; industry?: string; sic_description?: string;
  /** Where a crypto asset lives (core/internal/identity place.go): its chain, Native coin or Chain not known, and a token's
   *  address with its explorer. Absent for a stock. */
  place?: AssetPlace | null;
  /** On Portfolio ideas: the review's idea for this row. */
  idea?: ItemIdea | null;
  /** Client only: an add that the server has not answered yet (optimistic row). */
  pending?: boolean;
};
/** GET /api/watchlists/{id}/prices: a live quote per item id. `change_pct` is the move since the entry price. */
export type ItemPrice = { price: number | null; asset_type: string; subject_id: string; source?: string; liquidity_usd?: number; change_pct?: number;
  /** The newest stored mark served when the live sources did not answer in time (`source` is "stored"), its time, and
   *  whether it is older than two hours. */
  stored?: boolean; as_of?: string; stale?: boolean;
  /** Why there is no price (or why the stored one is out of date), in words that finish "Price unavailable: ...". */
  why?: string };
export type ItemPrices = Record<string, ItemPrice>;
/** GET /api/portfolio/price-history/{subject}: every stored price for one subject, oldest first. */
export type PricePoint = { price_value: number; liquidity_usd: number | null; source: string; timestamp: string };
/** GET /api/thesis: active, proposed and broken theses. portfolio_id null means it was written on the watchlist. */
export type ThesisRow = {
  id: string; subject_id: string; portfolio_id: string | null; version: number; status: string; stance: string | null; conviction: number | null;
  horizon_months: number | null; headline: string | null; confidence: string | null; created_at: string; ticker: string;
  predicates: number; tripping: number; breached: number;
};
/** GET /api/alerts?open=1: alerts not yet acknowledged, newest first (at most 200). */
export type AlertRow = {
  id: string; rule_id: string | null; subject_id: string | null; thesis_id: string | null; severity: string; title: string; body: string;
  payload: { pct?: number; price?: number; reference?: number; reference_kind?: string } | null; created_at: string; acknowledged_at: string | null;
  rule_type: string | null;
};
/** GET /api/alert-rules: price_vs_entry carries { down_pct, up_pct }. */
export type AlertRule = { id: string; scope: string; scope_id: string | null; type: string; params: Record<string, number | string | boolean>; enabled: boolean;
  channel?: string; cooldown_seconds?: number; created_by?: string };
/** What the add bar sends: the legacy asset_type plus what the operator typed; the asset page sends a subject id. */
export type AddSpec = { identifier: string; asset_type: 'crypto' | 'coin' | 'stock'; subject_id?: string; note?: string };
/** GET /api/watchlists/{id}/history?points=: every item's stored prices from its add date, by item id. */
export type ListHistory = Record<string, { timestamp: string; price_value: number }[]>;
/** A removal the core keeps for a short window (POST /api/portfolio/undo/{token} puts it back). */
export type UndoTicket = { undo_token: string; undo_ms: number; undo_until: string };
/** The body POST and PUT /api/alert-rules take. */
export type RuleBody = { scope?: 'global' | 'watchlist'; scope_id?: string | null; type?: string; params?: Record<string, number | string | boolean>;
  channel?: 'notify' | 'digest' | 'none'; cooldown_seconds?: number; enabled?: boolean };

export const listWatchlists = () => api.get<Watchlist[]>('/api/watchlists');
/** GET /api/watchlist-items/{id}/research: what the confirm says before a deep dive is queued (core portfolio.PreviewResearch). */
export type DeepDiveCost = { usd: string | null; partial: boolean; model: string; provider: string; waiting: boolean; all_off: boolean; sentence: string;
  cap_usd: string | null; daily_usd: string | null; spent_today: string; kill_switch: boolean; sized_on: number };
/** Where the Deep research stage stands for a deep dive queued now (core portfolio.ResearchBudget): `spent` means it is queued
 *  and starts after the reset (`until`, "00:00 UTC (1:00 pm NZ)"); `paused` that it waits for a resume; `sentence` says it
 *  in the controls' words; `fits` is how many deep dives today's budget still starts (-1 when it cannot be sized). */
export type ResearchBudget = { has_budget: boolean; budget_usd: number; spent_usd: number; left_usd: number; spent: boolean; paused: boolean;
  paused_by?: string; halted: boolean; resets_at?: string; until?: string; sentence: string; fits: number };
/** kind: the subject's kind (a stock runs the equity researchers); why: why it cannot be queued when researchable is false
 *  (a currency, or a Mandate pick researched in the last 14 days). budget is missing from an older core. */
export type ResearchPreview = { item_id: string; subject_id: string; name: string; kind?: string; researchable: boolean; why?: string; mandate_pick?: boolean;
  open: { id: string; status: string; created_at: string } | null; last_researched: string | null; last_report_id?: string; cost: DeepDiveCost;
  budget?: ResearchBudget };
/** GET /api/watchlists/{id}/research-preview?items=: the batch dialog's facts, each ticked item's preview, how many would be
 *  queued and what they cost together. */
export type BatchPreview = { items: ResearchPreview[]; count: number; total_usd: string | null; skipped: number; budget: ResearchBudget };
/** POST /api/watchlists/{id}/research: each item's outcome. */
export type BatchResult = { item_id: string; name: string; status: 'queued' | 'already_queued' | 'refused'; why?: string; job?: { id: string; status: string } };
export const getBatchPreview = (listId: string, itemIds: string[]) =>
  api.get<BatchPreview>(`/api/watchlists/${encodeURIComponent(listId)}/research-preview?items=${itemIds.map(encodeURIComponent).join(',')}`);
export const postBatchResearch = (listId: string, itemIds: string[]) =>
  api.post<{ results: BatchResult[]; queued: number }>(`/api/watchlists/${encodeURIComponent(listId)}/research`, { item_ids: itemIds });
export const getResearchPreview = (itemId: string) => api.get<ResearchPreview>(`/api/watchlist-items/${encodeURIComponent(itemId)}/research`);
/** POST /api/watchlist-items/{id}/research: one deep dive through the core's job path; 409 when one is queued or running. */
export const postResearch = (itemId: string) => api.post<{ job: { id: string; status: string; created_at: string }; existing: boolean }>(`/api/watchlist-items/${encodeURIComponent(itemId)}/research`, {});
export const getResearchCost = (listId: string) => api.get<DeepDiveCost>(`/api/watchlists/${encodeURIComponent(listId)}/research-cost`);
export const putResearchOnAdd = (listId: string, on: boolean) => apiFetch<{ id: string; research_on_add: boolean; was: boolean }>(`/api/watchlists/${encodeURIComponent(listId)}/research-on-add`, { method: 'PUT', body: { on } });
/** GET /api/subjects/{id}/lists: every list a coin is on, Mandate picks first (the asset page). */
export type OnList = { watchlist_id: string; name: string; owner: string; item_id: string; added_at: string; added_by: string; entry_price: number | null; entry_price_at: string | null };
export const getSubjectLists = (subjectId: string) => api.get<OnList[]>(`/api/subjects/${encodeURIComponent(subjectId)}/lists`);
export const listItems = (id: string) => api.get<WatchItem[]>(`/api/watchlists/${encodeURIComponent(id)}/items`);
export const getItemPrices = (id: string) => api.get<ItemPrices>(`/api/watchlists/${encodeURIComponent(id)}/prices`);
/** One subject's stored prices, thinned by the core to at most `points` (first and last kept). */
export const getPriceHistory = (subjectId: string, points = 240) => api.get<PricePoint[]>(`/api/portfolio/price-history/${encodeURIComponent(subjectId)}?points=${points}`);
export const getListHistory = (listId: string, points = 64) => api.get<ListHistory>(`/api/watchlists/${encodeURIComponent(listId)}/history?points=${points}`);
export const listOpenAlerts = () => api.get<AlertRow[]>('/api/alerts?open=1');
export const listAlertRules = () => api.get<AlertRule[]>('/api/alert-rules');

export const createWatchlist = (name: string) => api.post<Watchlist>('/api/watchlists', { name });
export const deleteWatchlist = (id: string) => apiFetch<{ status: string }>(`/api/watchlists/${encodeURIComponent(id)}`, { method: 'DELETE' });
export const addItem = (listId: string, spec: AddSpec) => api.post<WatchItem>(`/api/watchlists/${encodeURIComponent(listId)}/items`, spec);
export const deleteItem = (itemId: string) => apiFetch<{ status: string } & Partial<UndoTicket>>(`/api/watchlist-items/${encodeURIComponent(itemId)}`, { method: 'DELETE' });
export const postBookUndo = (token: string) => api.post<{ kind: string; label: string }>(`/api/portfolio/undo/${encodeURIComponent(token)}`, {});
export const ackAlert = (id: string) => api.post<{ id: string; acknowledged: boolean }>(`/api/alerts/${encodeURIComponent(id)}/ack`, {});
export const createRule = (b: RuleBody) => api.post<{ id: string }>('/api/alert-rules', b);
export const updateRule = (id: string, b: RuleBody) => apiFetch<{ id: string }>(`/api/alert-rules/${encodeURIComponent(id)}`, { method: 'PUT', body: b });
export const deleteRule = (id: string) => apiFetch<{ deleted: string }>(`/api/alert-rules/${encodeURIComponent(id)}`, { method: 'DELETE' });
