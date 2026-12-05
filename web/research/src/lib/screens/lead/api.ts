/**
 * The lead (core/internal/lead, migration 0060; the AI audit, section 4): once a day it reads what the desk already
 * knows and proposes a few chains of actions. It only proposes: every step carries its plain reason, the evidence
 * from stored rows with figures, what it would cost and which budget pays, what happens if you deny it, an expiry and
 * the job it would queue. Nothing runs until you accept. Every sentence here comes from the core; the console formats
 * figures and times only. Kept beside the screens so parallel branches never edit #lib/api.
 */
import { api } from '#lib/api';
import { apiFetch } from '#lib/api/fetch';

export type ChainKind = 'asset' | 'batch' | 'single';
export type ChainStatus = 'pending' | 'accepted' | 'partly_accepted' | 'denied' | 'expired' | 'running' | 'waiting_review' | 'done' | 'failed' | 'cancelled';
export type StepStatus = 'pending' | 'accepted' | 'denied' | 'skipped' | 'expired' | 'queued' | 'running' | 'waiting_review' | 'done' | 'failed' | 'undone';

/** One figure the step cites, and the stored row behind it. */
export type Evidence = { ref: string; kind: string; table: string; row_id: string; figure: string; href?: string };

export type Step = {
  id: string; seq: number; depends_on: number[]; action_type: string; action_label: string; tier: number; target: string;
  subject_id?: string; theme_id?: string; params: Record<string, unknown>; original_params?: Record<string, unknown>;
  reason: string; if_denied: string; evidence: Evidence[]; est_cost_usd: number; budget_stage?: string; budget_label?: string;
  /** What it would queue once accepted; never inserted before. */
  draft_job?: Record<string, unknown>; review_gate: boolean; status: StepStatus; auto_accepted: boolean;
  job_id?: string; job_status?: string; result_line?: string; undo: string; can_undo: boolean;
  outcome?: { grade?: string; line?: string }; expires_at: string;
};

export type LeadEvent = { id: number; chain_id?: string; proposal_id?: string; kind: string; actor: 'lead' | 'operator' | 'system'; reason: string; detail: Record<string, unknown>; at: string };

export type Chain = {
  id: string; run_id: string; kind: ChainKind; title: string; reason: string; status: ChainStatus; subject_id?: string; subject?: string;
  est_cost_usd: number; expires_at: string; created_at: string; decided_by?: string; decided_at?: string | null; decision_note?: string;
  auto_accepted: boolean; workflow_run_id?: string; steps: Step[]; events?: LeadEvent[]; budgets: string[];
};

export type LeadConfig = { enabled: boolean; max_chains: number; expiry_hours: number; budget_usd: number; has_budget: boolean; spent_usd: number; schedule: string };
export type LeadRun = { id: string; day: string; trigger: string; status: string; chains: number; refused: number; cost_usd: number | null; model?: string; error?: string; started_at: string; finished_at?: string | null; missing?: string[] };

export type Header = {
  config: LeadConfig; left_usd: number; halted: boolean; held?: string; pending_chains: number; running_chains: number; chains_today: number;
  accept_rate_30d: number | null; decided_30d: number; last_run?: LeadRun; next_run: string; as_of: string;
};

export type Threshold = { min_days: number; min_proposals: number; min_accept_pct: number };
export type TypeRecord = {
  made: number; accepted: number; denied: number; expired: number; decided: number; accept_rate: number | null; first_days: number; edited: number;
  outcomes: { scored_7d: number; scored_30d: number; good: number; neutral: number; poor: number; lines: string[] };
};
export type ActionType = {
  action_type: string; label: string; tier: number; never_auto: boolean; auto_accept: boolean; daily_cap: number; opted_in_by?: string; opted_in_at?: string | null;
  eligible: boolean; not_yet: string[]; record: TypeRecord; undo: string; threshold: Threshold;
};
export type Watch = { subject_id?: string; theme_id?: string; label: string; why: string; since: string };
export type CostView = { budget_usd: number; spent_today_usd: number; days: { day: string; cost_usd: number; runs: number }[]; line: string };

export const getLead = () => api.get<Header>('/api/lead');
export const getChains = (status: 'pending' | 'history') => api.get<{ status: string; chains: Chain[] }>(`/api/lead/chains?status=${status}`);
export const getChain = (id: string) => api.get<Chain>(`/api/lead/chains/${encodeURIComponent(id)}`);
export const getWatching = () => api.get<{ watching: Watch[] }>('/api/lead/watching');
export const getTrackRecord = () => api.get<{ types: ActionType[]; threshold: Threshold }>('/api/lead/track-record');
export const getCost = () => api.get<CostView>('/api/lead/cost');
export const getEvents = () => api.get<{ events: LeadEvent[] }>('/api/lead/events');

export const postChainDecision = (id: string, decision: 'accept' | 'deny', note?: string) =>
  api.post<Chain>(`/api/lead/chains/${encodeURIComponent(id)}/decide`, { decision, ...(note ? { note } : {}) });
export const postStepDecision = (id: string, decision: 'accept' | 'deny', note?: string) =>
  api.post<Chain>(`/api/lead/proposals/${encodeURIComponent(id)}/decide`, { decision, ...(note ? { note } : {}) });
export type ChainPatch = { order?: string[]; params?: Record<string, Record<string, unknown>>; review_gates?: Record<string, boolean> };
/** PATCH is not on the shared client (#lib/api); the lead screen calls it here so no other branch edits that file. */
export const patchChain = (id: string, p: ChainPatch) => apiFetch<Chain>(`/api/lead/chains/${encodeURIComponent(id)}`, { method: 'PATCH', body: p });
export const postReview = (id: string, decision: 'continue' | 'stop') => api.post<{ ok: boolean }>(`/api/lead/proposals/${encodeURIComponent(id)}/review`, { decision });
export const postUndo = (id: string) => api.post<{ ok: boolean; line: string }>(`/api/lead/proposals/${encodeURIComponent(id)}/undo`);
export const putSwitch = (enabled: boolean, confirmCostUsd?: number) =>
  api.put<Header>('/api/lead/settings', { enabled, ...(confirmCostUsd !== undefined ? { confirm_cost_usd: confirmCostUsd } : {}) });
export const postRunNow = () => api.post<{ run_id: string; status: string; line: string }>('/api/lead/runs');
export const putTrust = (type: string, autoAccept: boolean) => api.put<ActionType>(`/api/lead/action-types/${encodeURIComponent(type)}`, { auto_accept: autoAccept, confirm: true });

/** Money with two decimals; a cent or less reads as under a cent. */
export const usd = (v: number | null | undefined) => (v === null || v === undefined ? 'not known' : v > 0 && v < 0.005 ? 'under $0.01' : `$${v.toFixed(2)}`);
export const pct = (v: number | null | undefined) => (v === null || v === undefined ? 'not known' : `${Math.round(v * 100)}%`);
export const KIND_WORD: Record<ChainKind, string> = { asset: 'Asset chain', batch: 'Batch', single: 'Single step' };
export const STEP_WORD: Record<StepStatus, string> = {
  pending: 'Waiting for you', accepted: 'Accepted', denied: 'Denied', skipped: 'Skipped', expired: 'Expired', queued: 'In the queue',
  running: 'Running', waiting_review: 'Result ready for review', done: 'Done', failed: 'Failed', undone: 'Undone',
};
export const CHAIN_WORD: Record<ChainStatus, string> = {
  pending: 'Waiting for you', accepted: 'Accepted', partly_accepted: 'Partly accepted', denied: 'Denied', expired: 'Expired', running: 'Running',
  waiting_review: 'Waiting for your review', done: 'Done', failed: 'Failed', cancelled: 'Stopped',
};
/** Hours and minutes left before a proposal expires, from a fixed now. */
export function expiresIn(at: string, now = Date.now()): string {
  const ms = new Date(at).getTime() - now;
  if (ms <= 0) return 'expired';
  const h = Math.floor(ms / 3_600_000);
  if (h >= 1) return `expires in ${h}h`;
  return `expires in ${Math.max(1, Math.round(ms / 60_000))}m`;
}
