// The research on a coin, read through Mandate's own door (/api/research/...). One research per coin, the same for
// everyone who opens it: reading it never starts any work. A part that did not load is null and its section says so.
import { api } from '$lib/api';

const R = '/api/research/';
const enc = encodeURIComponent;
const get = <T>(path: string) => api<T>(R + path);
/** A read that may fail on its own without taking the page with it. */
const soft = <T>(p: Promise<T>): Promise<T | null> => p.catch(() => null);

export type Subject = { id: string; identifier: string | null; name: string | null; status?: string; updated_at?: string };
export type ReportRow = { id: string; created_at: string; confidence: number | null; score_total: number | null; summary: string | null; bundle_id?: string | null; value_word?: string | null; value_gap_pct?: number | null; value_low_pct?: number | null; value_high_pct?: number | null; value_band?: string | null };
export type SubjectAnswer = { subject: Subject; reports: ReportRow[]; token?: { symbol: string | null; solana_mint: string | null } | null };
/** A row of the wallet's researched coins (subjects?wallet=). */
export type SubjectListRow = Subject & { reports?: number; latest_report_id?: string | null; latest_score?: number | null; latest_confidence?: number | null; latest_summary?: string | null; latest_rated_at?: string | null };

export type Range = '24h' | '7d' | '30d' | '90d';
export type Market = {
  source: string; as_of: string | null; price_usd: number | null; change_pct: Partial<Record<Range, number | null>>;
  market_cap_usd: number | null; fdv_usd: number | null; volume_24h_usd: number | null; liquidity_usd: number | null; dex?: string;
  series: Partial<Record<Range, { t: number; v: number }[]>>; ranges: Range[];
};
export type Link = { kind: string; label: string; url: string };
export type Identity = { symbol?: string; name?: string; address?: string; coingecko_id?: string; direct: Link[]; project: Link[] };
export type Check = { name: string; label: string; state: 'pass' | 'fail' | 'skipped' | 'retry' | 'not_configured'; says: string; fails: string; source?: string };
export type Finding = {
  checks: { passed: boolean | null; at: string | null; rows: Check[]; holders: number | null; top10_pct: number | null } | null;
  research: { job_status?: string; bundle_id?: string; bundle_status?: string; bundle_at: string | null; running: boolean };
};

export type Predicate = {
  predicate_id: string; severity: 'fatal' | 'structural' | 'watch'; claim: string; breach_means?: string | null;
  state: 'holding' | 'tripping' | 'breached' | 'broken' | 'unevaluable' | string; trip_count: number; required: number;
  last_value: string | null; last_checked_at: string | null;
  reading?: { words?: { rule?: string; latest?: string; gap?: string } };
};
export type ThesisVersion = { id: string; version: number; status: string; stance: string; horizon_months: number; headline: string; body?: string; created_at: string; superseded_at: string | null; predicates?: Predicate[]; last_checked_at: string | null; what_changed?: { lines: string[] } | null };
export type Thesis = { state: string; current: ThesisVersion | null; versions: ThesisVersion[]; build: { status: string } | null; next_check_at: string };

export type Evidence = { id: number; component?: string | null; source_url: string | null; retrieved_at: string | null; claim: string; excerpt: string | null; supports: boolean; reliability: string | null; role?: string | null; claim_id?: string | null };
export type ScorePart = { points: number; max: number; why?: string };
export type Scenario = { name: 'bull' | 'base' | 'bear' | string; probability: number | null; assumption: string; implied_change_pct: number | null; horizon_days?: number | null };
export type ValuationText = { value_measured_in?: string; fair_value_basis?: string; market_implied?: string; gap?: string; mechanism?: string; catalysts?: string[]; comparables?: unknown[]; margin_of_safety?: string };
/** The report's own call: the longer view, bull, base and bear, what would drop it and the valuation in words. */
export type ReportCall = { direction?: string | null; benchmark?: string | null; horizon_days?: number | null; invalidation?: string | null; what_market_misses?: string | null; scenarios?: Scenario[] | null; valuation?: ValuationText | null };
export type Report = {
  id: string; created_at: string; summary: string | null; thesis: string | null; counter_thesis: string | null; confidence: number | null;
  unknowns: string[] | null; risks: string[] | null; score_total: number | null; score_components: { components?: Record<string, ScorePart> } | null; bundle_id?: string | null;
} & Pick<ReportRow, 'value_word' | 'value_gap_pct' | 'value_low_pct' | 'value_high_pct' | 'value_band'>;
export type ReportAnswer = { report: Report; evidence: Evidence[]; call?: ReportCall | null };

export type DiveRow = { id: string; subject_id: string | null; subject?: string | null; status: string; started_at: string; finished_at: string | null; report_id?: string | null };
export type DiveRun = { id: string; role: string | null; status: string; started_at: string; finished_at: string | null; evidence_rows: number; stage?: 'research' | 'challenge' | 'review'; summary?: string | null };
export type Attack = { target_claim_id: string; attack: string; verdict: string; resolving_fact: string | null };
export type Dive = {
  bundle: { id: string; subject_id: string | null; status: string; started_at: string; finished_at: string | null };
  runs: DiveRun[]; attacks: Attack[];
  report: { id: string; score_total: number | null; confidence: number | null; direction: string | null; horizon_days: number | null; summary: string | null; benchmark?: string | null } | null;
};

export type AskSource = { claim: string; source: string; date: string | null; url: string | null; ref?: string; web?: boolean };
export type Ask = {
  id: string; question: string; fresh: boolean; status: 'queued' | 'running' | 'done' | 'failed' | 'cancelled' | string; created_at: string; finished_at: string | null;
  answer: { answer: string; would_change?: string[]; sources?: AskSource[]; gaps?: string[] } | null;
};
export type AskList = { quote?: { enabled: boolean; ready: boolean }; asks: Ask[] };
export type Session = { signed_in: boolean; admin: boolean; asks_today?: number; asks_limit?: number };

export const getSubject = (id: string) => get<SubjectAnswer>(`subjects/${enc(id)}`);
export const getReport = (id: string) => get<ReportAnswer>(`reports/${enc(id)}`);
export const getDive = (id: string) => get<Dive>(`bundles/${enc(id)}`);
export const getDives = (subjectId: string) => get<DiveRow[]>(`bundles?subject_id=${enc(subjectId)}`);
export const getAsks = (subjectId: string) => get<AskList>(`subjects/${enc(subjectId)}/asks`);
export const postAsk = (subjectId: string, question: string, fresh: boolean) => api<unknown>(`${R}subjects/${enc(subjectId)}/asks`, { method: 'POST', body: JSON.stringify({ question, fresh }) });
export const getSession = () => get<Session>('session');
export const walletSubjects = (wallet: string) => get<SubjectListRow[]>(`subjects?wallet=${enc(wallet)}`);
export const walletDives = (wallet: string) => get<DiveRow[]>(`bundles?wallet=${enc(wallet)}`);

/** Everything the shared research holds on one coin. */
export type CoinResearch = {
  subject: SubjectAnswer | null; market: Market | null; identity: Identity | null; thesis: Thesis | null; finding: Finding | null;
  dives: DiveRow[]; report: ReportAnswer | null; dive: Dive | null;
};
export async function getCoinResearch(id: string): Promise<CoinResearch> {
  const p = `subjects/${enc(id)}`;
  const [subject, market, identity, thesis, finding, dives] = await Promise.all([
    soft(getSubject(id)), soft(get<Market>(`${p}/market`)), soft(get<Identity>(`${p}/identity`)), soft(get<Thesis>(`${p}/thesis`)), soft(get<Finding>(`${p}/finding`)), soft(getDives(id))
  ]);
  const latest = subject?.reports?.[0] ?? null;
  const list = [...(dives ?? [])].sort((a, b) => Date.parse(b.started_at) - Date.parse(a.started_at));
  const report = latest ? await soft(getReport(latest.id)) : null;
  const diveId = report?.report.bundle_id ?? list.find((d) => d.report_id === latest?.id)?.id ?? list.find((d) => d.status === 'done')?.id ?? null;
  const dive = diveId ? await soft(getDive(diveId)) : null;
  return { subject, market, identity, thesis, finding, dives: list, report, dive };
}
