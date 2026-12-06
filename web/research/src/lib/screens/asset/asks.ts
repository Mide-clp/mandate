/**
 * Ask Mandate on the asset page (migration 0062, core/internal/asks): a question you type, optionally against a second
 * asset and with fresh web research, answered by one job into a structured answer. GET /api/subjects/{id}/asks says what
 * a question costs now and lists the asset's questions, newest first; POST queues one; POST
 * /api/asks/{id}/proposals/{seq}/decide records Accept or Deny on what an answer proposes, and runs nothing. Every
 * sentence (line, state, held, the ratio line) comes from the core or the worker; the console formats figures only.
 */
import { api } from '#lib/api';

const enc = encodeURIComponent;

/** Plain, compare, fresh, fresh with compare: the four shapes a question is quoted at. */
export type Shape = 'plain' | 'compare' | 'fresh' | 'fresh_compare';
export const shapeOf = (fresh: boolean, compare: boolean): Shape => (fresh && compare ? 'fresh_compare' : fresh ? 'fresh' : compare ? 'compare' : 'plain');

export type AskQuote = {
  enabled: boolean; ready: boolean; line?: string; fix?: 'settings' | '';
  budget_usd: number | null; spent_usd: number; left_usd: number | null; cap_usd: number; cap_fresh_usd: number;
  estimates: Record<Shape, number>; typical: boolean; resets_at: string;
};
/** One case: a price per unit in US dollars, its probability (0 to 1), its timeframe and its reasons or risks. */
export type AskCase = { price: number; probability: number; timeframe: string; points: string[] };
export type AskSource = { claim: string; ref: string; source: string; date: string | null; url: string | null; web: boolean };
export type AskCompare = {
  subject_id: string; name: string; symbol: string; price_now: number | null; price_day: string | null;
  bull: AskCase; bear: AskCase; ratio: number | null; ratio_line: string; verdict: string;
};
export type AskAnswerBody = {
  answer: string; price_now: number | null; price_day: string | null; bull: AskCase; bear: AskCase;
  ratio: number | null; ratio_line: string; would_change: string[]; sources: AskSource[]; compare: AskCompare | null;
  gaps?: string[]; fresh?: { asked: boolean; searches: number; removed_lines: number };
};
export type ProposalAction = 'watch' | 'buy' | 'close' | 'add_condition';
export type AskProposal = {
  id: string; seq: number; action: ProposalAction; subject_id: string | null; subject_name: string; title: string; reason: string;
  detail: { condition?: string }; status: 'pending' | 'accepted' | 'denied' | 'expired'; decided_by: string | null; decided_at: string | null; expires_at: string;
};
export type AskStatus = 'queued' | 'running' | 'done' | 'failed' | 'cancelled';
export type Ask = {
  id: string; subject_id: string; subject_name: string; compare_subject_id: string | null; compare_name: string | null;
  question: string; fresh: boolean; status: AskStatus; state: string; held?: string;
  est_cost_usd: number | null; cap_usd: number; cost_usd: number | null; model: string | null; error: string | null;
  answer: AskAnswerBody | null; job_id: string | null; created_at: string; finished_at: string | null; proposals: AskProposal[];
};
export type AskList = { subject_id: string; quote: AskQuote; open: boolean; asks: Ask[] };
export type AskInput = { question: string; compare_subject_id?: string; fresh: boolean };
export type AskQueued = { ask: Ask; job_id: string; line: string };
export type AskDecided = { proposal: AskProposal; next?: { label: string; href?: string; watch?: boolean; line: string }; line: string };

export const getAsks = (id: string) => api.get<AskList>(`/api/subjects/${enc(id)}/asks`);
export const postAsk = (id: string, body: AskInput) => api.post<AskQueued>(`/api/subjects/${enc(id)}/asks`, body);
export const decideProposal = (askId: string, seq: number, decision: 'accept' | 'deny') =>
  api.post<AskDecided>(`/api/asks/${enc(askId)}/proposals/${seq}/decide`, { decision });

/** The starter questions that fill the box. */
export const STARTERS = [
  { key: 'updown', label: 'Upside vs downside', text: 'Research this and compare the upside with the downside risk: a bull and a bear price, how likely each is, and over what time.' },
  { key: 'compare', label: 'Compare with...', text: 'Compare it with the asset I picked: which has the better upside against its downside, and why?', plain: 'Compare it with the coin I picked: which has the better upside against its downside, and why?' },
  { key: 'break', label: 'What would break the thesis?', text: 'What would break the thesis? Name the conditions, with figures and dates, that would change the view.' },
  { key: 'entry', label: 'Is now a good entry?', text: 'Is now a good entry? Weigh today\'s price against the bull and bear cases and what the stored history says.', plain: 'Is now a good entry? Weigh today\'s price against the bull and bear cases and its price history.' },
] as readonly { key: string; label: string; text: string; plain?: string }[];

/** "about $0.09" under a cent shows three decimals. */
export const usd = (v: number | null | undefined) => (v === null || v === undefined || !Number.isFinite(v) ? 'not known' : v > 0 && v < 0.01 ? `$${v.toFixed(3)}` : `$${v.toFixed(2)}`);
