/**
 * The monitored thesis as the research views show it (core/internal/portfolio/thesis_view.go and thesis_api.go;
 * operator, 13 Oct 2026: "I don't see thesis or no thesis in research section or page"). GET
 * /api/subjects/{id}/thesis is one asset's whole thesis state; GET /api/thesis/states one line per asset that has a
 * thesis or a build job (the stage chips and What needs you); accept, reject and build are the operator's writes.
 * Every sentence comes from the core; the console formats times only. Kept beside the screens so parallel branches
 * never edit #lib/api.
 */
import { api } from '#lib/api';
import type { Predicate } from '#lib/screens/themes/api';
import type { Reading } from '#lib/screens/portfolio/trade';

export type ThesisState = 'proposed' | 'broken' | 'stale' | 'tripping' | 'active' | 'building' | 'failed' | 'none' | 'unlisted' | 'not_applicable';
/** Why newer research makes a standing version out of date (core/internal/portfolio/thesis_stale.go). */
export type ThesisStale = {
  /** "the 13 Oct research disagrees (overvalued vs hold)" */
  short: string;
  /** The whole line: "Out of date: ...; rebuild to refresh." */
  sentence: string;
  reasons: { rule: 'direction' | 'valuation' | 'targets' | 'filings' | 'age_filings' | string; short: string; text: string }[];
  report_id: string; report_at: string; age_days: number;
};
/** What a build recorded against the version before it in the same scope. */
export type WhatChanged = { since_version: number; since_date?: string; lines: string[] };
/**
 * One invalidation condition with its live state: the theme checklist's line, with what it compared (reading) and,
 * when it could never have been a fair test, why (faulty; a trade that locks it never counts it).
 */
export type ThesisPredicate = Predicate & { first_trip_at?: string | null; name?: string; reading?: Reading; faulty?: string };
export type ThesisVersion = {
  id: string; version: number; status: string;
  /** The engine's own stance word (accumulate, hold, trim, exit, avoid), shown as the research's stance. */
  stance: string; conviction: number | null; horizon_months: number; headline: string; body?: string; confidence: string;
  created_at: string; superseded_at: string | null; supersede_reason: string | null; portfolio_id: string | null;
  /** "your watchlists" or the book's name. */
  scope: string; report_id: string | null; predicates?: ThesisPredicate[]; last_checked_at: string | null;
  /** Null unless newer research makes it out of date; can_rebuild offers Build again for its own scope. */
  stale?: ThesisStale | null; can_rebuild?: boolean; what_changed?: WhatChanged | null;
};
export type ThesisBuild = {
  job_id: string; status: 'queued' | 'running' | 'done' | 'failed' | 'cancelled' | string; created_at: string; started_at: string | null;
  finished_at: string | null; error?: string; reason?: string; offences?: string[]; held?: string;
};
export type ThesisEstimate = { usd: number | null; typical: boolean; samples: number; text: string };
export type ThesisBudget = { has_budget: boolean; budget_usd: number; left_usd: number; paused: boolean; halted: boolean; sentence: string };
export type ThesisView = {
  subject_id: string; kind: string; state: ThesisState; word: string; why?: string;
  listed: boolean; in_book: boolean; researched: boolean;
  current: ThesisVersion | null; proposed: ThesisVersion | null; others: ThesisVersion[]; versions: ThesisVersion[];
  build: ThesisBuild | null; next_check_at: string; checks_paused: boolean;
  can_build: boolean; build_label?: string; estimate: ThesisEstimate; budget: ThesisBudget;
  /** The held asset's locked trade thesis, shown first as "Trade thesis, locked [date]"; current is then the research
   *  view, shown under it when it is another version (research_differs). */
  trade?: import('#lib/screens/portfolio/trade').TradeLock | null; research_differs?: boolean;
  /** The standing research (watchlists) version when the trade locked another one: the Research view. */
  research?: ThesisVersion | null;
  /** The core's one sentence settling the position thesis, the research thesis and the latest report (verdict.go). */
  verdict_line?: string;
};
export type ThesisStateRow = {
  subject_id: string; name: string; state: ThesisState; word: string; thesis_id?: string; proposed_id?: string; at: string; reason?: string;
  /** The newest build failed, also when an older version still stands (a failed rebuild). */
  build_failed?: boolean;
  /** A standing version (the leading one, else another scope's) is out of date: why, for which scope and version;
   *  stale_waiting when a proposed successor already waits. */
  stale?: boolean; stale_short?: string; stale_scope?: string; stale_version?: number; stale_waiting?: boolean;
  /** A book holds it with a locked trade thesis: newer research never asks for a rebuild of the trade's thesis. */
  locked?: boolean;
};

export const getSubjectThesis = (id: string) => api.get<ThesisView>(`/api/subjects/${encodeURIComponent(id)}/thesis`);
export const getThesisStates = () => api.get<ThesisStateRow[]>('/api/thesis/states');
export const acceptThesis = (id: string) => api.post<{ thesis_id: string; status: string }>(`/api/thesis/${encodeURIComponent(id)}/accept`, {});
export const rejectThesis = (id: string) => api.post<{ thesis_id: string; status: string }>(`/api/thesis/${encodeURIComponent(id)}/reject`, {});
export const buildThesis = (subjectId: string) =>
  api.post<{ job_id: string; kind: string; subject_id: string }>('/api/thesis/build', { subject_id: subjectId, user_reason: 'built from the asset page' });
/** Build again on an out of date version: a proposed successor for that version's own scope, from the newest report. */
export const rebuildThesis = (subjectId: string, thesisId: string) =>
  api.post<{ job_id: string; kind: string; subject_id: string }>('/api/thesis/build', { subject_id: subjectId, rebuild_of: thesisId });
