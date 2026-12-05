/**
 * Research and theses from the book, and the daily portfolio review (core/internal/portfolio/position_actions.go,
 * review.go, review_api.go; operator, 14 Oct 2026: "there's no way to run research/thesis from my portfolio"). Kept
 * beside the screen so parallel branches never edit #lib/api. Every sentence comes from the core; the console formats
 * money and times only. Writes go through api.post, so they carry the sign-in like every other write.
 */
import { api } from '#lib/api';
import type { ResearchPreview, ResearchBudget } from '#lib/screens/watchlist/api';
import type { ThesisState, ThesisBuild, ThesisBudget, ThesisEstimate } from '#lib/screens/thesis/api';

/** A position's thesis on its row: the chip, and Build thesis or Rebuild thesis now, or why not. */
export type PositionThesis = {
  state: ThesisState; word: string; thesis_id?: string; version?: number; scope?: string; stale?: string;
  /** build (nothing stands in this book), rebuild (a proposed successor to the book's version), or empty: off. */
  action?: 'build' | 'rebuild' | ''; label: string; why?: string; build?: ThesisBuild | null;
};
/** One open position with its research and thesis state. `why` says why Research this is off, when it is. */
export type PositionRow = {
  subject_id: string; ticker: string; kind: string; researchable: boolean; why?: string;
  open: { id: string; status: string; created_at: string; started_at?: string | null } | null;
  last_researched: string | null; last_report_id?: string; cost_usd: number | null; thesis: PositionThesis;
};
export type BatchTotals = { count: number; total_usd: number | null; skipped: number };
/** GET /api/portfolio/positions/research?portfolioId=: the book's positions, both budgets, what each batch queues. */
export type PositionsView = {
  portfolio_id: string; book: string; positions: PositionRow[];
  research_budget: ResearchBudget; research_block?: string;
  thesis_budget: ThesisBudget; thesis_block?: string; thesis_estimate: ThesisEstimate;
  research: BatchTotals; theses: BatchTotals;
};
export type PositionResult = { subject_id: string; name: string; status: 'queued' | 'already_queued' | 'refused'; why?: string; job_id?: string; job?: { id: string; status: string } };

const pq = (pid: string) => `portfolioId=${encodeURIComponent(pid)}`;
const seg = (s: string) => encodeURIComponent(s);

export const getPositionsResearch = (pid: string) => api.get<PositionsView>(`/api/portfolio/positions/research?${pq(pid)}`);
/** The Research this confirm's preview for a held asset (the watchlists' preview, item_id is the asset's id). */
export const getPositionPreview = (pid: string, subject: string) => api.get<ResearchPreview>(`/api/portfolio/positions/${seg(subject)}/research?${pq(pid)}`);
export const postPositionResearch = (pid: string, subject: string) =>
  api.post<{ job: { id: string; status: string; created_at: string }; existing: boolean }>(`/api/portfolio/positions/${seg(subject)}/research`, { portfolio_id: pid });
export const postPositionThesis = (pid: string, subject: string) =>
  api.post<{ job_id: string; kind: string; subject_id: string; action: 'build' | 'rebuild' }>(`/api/portfolio/positions/${seg(subject)}/thesis`, { portfolio_id: pid });
export const postResearchAll = (pid: string) => api.post<{ queued: number; results: PositionResult[] }>('/api/portfolio/positions/research', { portfolio_id: pid });
export const postThesesAll = (pid: string) => api.post<{ queued: number; results: PositionResult[] }>('/api/portfolio/positions/theses', { portfolio_id: pid });

// ---- the daily review ----

export type ReviewKnobs = { research_days: number; move_pct: number; daily_dives: number; ideas_daily: number; min_stock_mcap_usd: number; min_crypto_mcap_usd: number };
export type CallQuote = { usd: number | null; model?: string; sized: boolean; samples: number };
export type ReviewEstimate = {
  positions: number; note: CallQuote; lines: CallQuote; notes_usd: number | null; daily_usd: number | null;
  deep_dive_usd: number | null; max_dives_usd: number | null; budget_usd: number | null; share: number | null; within: boolean; sentence: string;
};
/** GET /api/portfolio/review/settings: the switch, the time, the knobs and what a day is expected to cost. */
export type ReviewSettings = {
  enabled: boolean; at: string; at_words: string; time_zone: string; next_run_at: string; after: string; knobs: ReviewKnobs;
  estimate: ReviewEstimate; portfolio_budget: ThesisBudget; research_budget: ResearchBudget; alert_on: boolean;
  last_run_at: string | null; paused: boolean;
};
export type ReviewRow = {
  id: string; day: string; status: 'running' | 'done' | 'failed' | 'skipped'; trigger: 'schedule' | 'you'; started_at: string; finished_at: string | null;
  positions: number; escalated: number; waiting: number; ideas: number; line: string; error?: string;
};
export type ReviewStatus = 'steady' | 'watch' | 'attention';
export type ReviewItem = {
  id: string; subject_id: string; portfolio_id: string; book: string; ticker: string; kind: string; status: ReviewStatus;
  thesis_state: ThesisState; thesis_word: string; changes: string[]; action: string; escalation?: string; escalation_word?: string;
  note?: string; note_at?: string | null; note_state: 'written' | 'queued' | 'running' | 'failed' | 'none'; note_why?: string;
  price: number | null; move_pct: number | null;
};
export type Escalation = {
  id: string; subject_id: string; ticker: string; reason: string; word: string; detail?: string; status: 'pending' | 'queued' | 'done' | 'dropped';
  job_id?: string; job_status?: string; created_at: string; queued_at?: string | null;
};
export type Idea = {
  id: string; subject_id: string; item_id?: string; key: string; market: 'stocks' | 'crypto'; symbol: string; name?: string;
  source_subject_id: string; source_ticker: string; sources: string[]; reason: string; why_line?: string; score: number; rejected: boolean;
  created_at: string; last_seen_at: string;
};
export type ReviewCost = { notes_usd: number; lines_usd: number; deep_dives_usd: number; deep_dives: number; total_usd: number };
/** GET /api/portfolio/review[?day=YYYY-MM-DD]: a day's review (the newest by default). */
export type ReviewView = {
  review: ReviewRow | null; items: ReviewItem[]; queued: Escalation[]; waiting: Escalation[]; waiting_why?: string; ideas: Idea[];
  cost_today: ReviewCost; days: string[]; settings: ReviewSettings;
  /** The Portfolio ideas list ("" until the first idea). */
  ideas_list_id: string;
};
export type ReviewRun = { review_id: string; day: string; positions: number; notes: number; escalated: number; waiting: number; ideas: number; line: string; held?: string };

export const getReview = (day?: string | null) => api.get<ReviewView>(`/api/portfolio/review${day ? `?day=${encodeURIComponent(day)}` : ''}`);
export const getReviewSettings = () => api.get<ReviewSettings>('/api/portfolio/review/settings');
export const postReviewRun = () => api.post<ReviewRun>('/api/portfolio/review/run', {});

export type { ItemIdea } from '#lib/screens/watchlist/api';
