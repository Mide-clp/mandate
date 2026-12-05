/**
 * Research area queries (revamp/research) and the row shaping each list declares. Thunks only, no markup, no
 * formatting beyond the plain words a row carries. Keys use the SSE entity names, so the bridge refreshes them.
 */
import { createQuery, createInfiniteQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import {
  listSubjects, listReports, getResearchCounts, listCandidates, listFeeds, listBundles, listRuns, listEvidence, listJobs, getGateThresholds,
  putSubjectStatus, regateCandidate, queueDeepDive,
  type Subject, type Report, type CandidateFull, type Bundle, type Run, type Evidence, type Job, type UndoTicket,
} from '#lib/api';

/** True totals; an older mandate without the endpoint answers 404 and the screens fall back to the list lengths. */
export const useCounts = (on: () => boolean = () => true) => createQuery(() => ({ queryKey: ['subject', 'counts'] as const, queryFn: getResearchCounts, retry: false, staleTime: 60_000, enabled: on() }));
export const useSubjects = (on: () => boolean = () => true) => createQuery(() => ({ queryKey: keys.subject.all(), queryFn: () => listSubjects(), enabled: on() }));
/** Assets a page at a time (GET /api/subjects?limit&offset), for the lists that page with Load more. The wrapper keeps
 * the shape the screens read (data is the flat list so far), plus more() and the paging state. */
export const SUBJECT_PAGE = 200;
export const useSubjectPages = () => {
  const q = createInfiniteQuery(() => ({
    queryKey: [...keys.subject.all(), 'pages'] as const,
    queryFn: ({ pageParam }: { pageParam: number }) => listSubjects({ limit: SUBJECT_PAGE, offset: pageParam }),
    initialPageParam: 0,
    getNextPageParam: (last: Subject[], all: Subject[][]) => (last.length < SUBJECT_PAGE ? undefined : all.length * SUBJECT_PAGE),
  }));
  return {
    get data() { return q.data?.pages.flat(); },
    get status() { return q.status; }, get isPending() { return q.isPending; }, get isError() { return q.isError; }, get error() { return q.error; },
    get hasMore() { return q.hasNextPage; }, get loadingMore() { return q.isFetchingNextPage; },
    more: () => q.fetchNextPage(),
  };
};
export const useReports = () => createQuery(() => ({ queryKey: keys.report.all(), queryFn: listReports }));
export const useCandidates = (on: () => boolean = () => true) => createQuery(() => ({ queryKey: keys.candidate.all(), queryFn: listCandidates, enabled: on() }));
export const useFeeds = () => createQuery(() => ({ queryKey: keys.feeds.all(), queryFn: listFeeds, staleTime: 60_000 }));
export const useBundles = (on: () => boolean = () => true) => createQuery(() => ({ queryKey: keys.bundle.all(), queryFn: listBundles, enabled: on() }));
export const useRuns = (on: () => boolean = () => true) => createQuery(() => ({ queryKey: keys.run.all(), queryFn: listRuns, enabled: on() }));
export const useJobs = () => createQuery(() => ({ queryKey: keys.job.all(), queryFn: listJobs, staleTime: 60_000 }));
export const useEvidence = (on: () => boolean = () => true) => createQuery(() => ({ queryKey: keys.evidence.all(), queryFn: listEvidence, enabled: on() }));
export const useThresholds = () => createQuery(() => ({ queryKey: keys.gate_thresholds.all(), queryFn: getGateThresholds, staleTime: 300_000 }));

/** Watch and Reject on an asset: pessimistic, with the server's undo ticket (same rung as Home's queue). */
export const useStatusVerb = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: async ({ id, status }: { id: string; status: 'watchlist' | 'vetoed' }) => {
      const t0 = performance.now();
      const ticket: UndoTicket = (await putSubjectStatus(id, status)) ?? {};
      return { ticket, rtt: performance.now() - t0 };
    },
    onSettled: () => { qc.invalidateQueries({ queryKey: keys.subject.all() }); qc.invalidateQueries({ queryKey: keys.needs_you.all() }); qc.invalidateQueries({ queryKey: ['stages'] }); },
  }));
};
export const useRecheck = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: (id: string) => regateCandidate(id), onSettled: () => { qc.invalidateQueries({ queryKey: keys.candidate.all() }); qc.invalidateQueries({ queryKey: ['stages'] }); } }));
};
export const useDeepDive = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: (c: { kind: string; chain: string | null; identifier: string; name: string | null }) => queueDeepDive(c),
    onSettled: () => { qc.invalidateQueries({ queryKey: keys.job.all() }); qc.invalidateQueries({ queryKey: keys.bundle.all() }); },
  }));
};

export const KIND: Record<string, string> = { coin: 'Coin', token: 'Token', protocol: 'Protocol', stock: 'Stock', fx: 'Currency', cash: 'Cash', selftest: 'Self-test', project: 'Project' };
export const kindWord = (k: string | null | undefined) => (k ? (KIND[k] ?? k[0].toUpperCase() + k.slice(1)) : 'Asset');
const short = (s: string) => (s.length > 16 ? `${s.slice(0, 6)}...${s.slice(-4)}` : s);
/** The first sentence of a report summary, for a one-line reason under the name. */
export const firstSentence = (s: string | null | undefined) => {
  if (!s) return null;
  const m = /^(.+?[.!?])(\s|$)/.exec(s.trim());
  return (m ? m[1] : s.trim()).replace(/\s+/g, ' ');
};

// Assets (subjects) joined with their latest report.
export type SubjectRow = {
  id: string; name: string; identifier: string | null; kind: string; chain: string | null; stage: string;
  score: number | null; chance: number | null; reports: number | null; created_at: string; updated_at: string;
  summary: string | null; rated_at: string | null; url: string | null;
  /** The latest report's direction word (the value axis, M8), when it has one. */
  value_word?: string | null;
};
export const latestReports = (reports: Report[] | undefined) => {
  const by = new Map<string, Report>();
  for (const r of reports ?? []) { const cur = by.get(r.subject_id); if (!cur || r.created_at > cur.created_at) by.set(r.subject_id, r); }
  return by;
};
export const subjectRows = (subjects: Subject[] | undefined, reports: Report[] | undefined): SubjectRow[] => {
  const latest = latestReports(reports);
  return (subjects ?? []).map((s) => {
    const r = latest.get(s.id);
    return {
      id: s.id, name: s.name || (s.identifier ? short(s.identifier) : s.id.slice(0, 8)), identifier: s.identifier, kind: s.kind, chain: s.chain, stage: s.status,
      // The core's latest report fields come from one report, so the score and the chance never mix two reports; an
      // older core without them falls back to the capped report list.
      score: s.latest_report_id !== undefined ? (s.latest_score ?? null) : s.best_score, chance: s.latest_report_id !== undefined ? (s.latest_confidence ?? null) : (r?.confidence ?? null),
      reports: s.reports ?? null, created_at: s.created_at, updated_at: s.updated_at,
      summary: s.latest_summary ?? r?.summary ?? null, rated_at: s.latest_rated_at ?? r?.created_at ?? null, url: s.url,
      value_word: (s as Subject & { value_word?: string | null }).value_word ?? null,
    };
  });
};
export const assetLine = (r: SubjectRow) => [kindWord(r.kind), r.chain, r.identifier && r.identifier !== r.name.toLowerCase() ? short(r.identifier) : null].filter(Boolean).join(' · ');

// New finds (candidates) and their safety checks.
export type CandidateRow = {
  id: string; name: string; identifier: string; kind: string; chain: string | null; feed: string; status: string;
  tvl: number | null; tvl7d: number | null; boost: number | null; seen: number; first_seen: string | null; last_seen: string;
  subject_id: string | null; url: string | null; symbol: string | null;
};
export const candidateRows = (cs: CandidateFull[] | undefined): CandidateRow[] => (cs ?? []).map((c) => ({
  id: c.id, name: c.name || (c.symbol && c.symbol !== '-' ? c.symbol : short(c.identifier)), identifier: c.identifier, kind: c.kind ?? 'token', chain: c.chain,
  feed: (c.feeds ?? []).join(', '), status: c.status, tvl: c.signals?.tvl_usd ?? null, tvl7d: c.signals?.tvl_change_7d_pct ?? null,
  boost: c.signals?.boost_amount ?? null, seen: c.seen_count, first_seen: c.first_seen ?? null, last_seen: c.last_seen,
  subject_id: c.subject_id ?? null, url: c.url ?? null, symbol: c.symbol && c.symbol !== '-' ? c.symbol : null,
}));
export const FEED: Record<string, string> = { defillama: 'DefiLlama', dexscreener: 'DexScreener', coingecko: 'CoinGecko' };
export const feedWord = (f: string) => f.split(', ').map((x) => FEED[x] ?? x).join(', ');

// Deep dives (bundles).
export type BundleRow = {
  id: string; subject: string; subject_id: string | null; status: string; runs: number; cost: number | null; budget: number | null;
  started_at: string; finished_at: string | null; took: string | null; error: string | null; report_id: string | null;
};
export const took = (a: string, b: string | null) => {
  if (!b) return null;
  const s = Math.max(0, Math.round((Date.parse(b) - Date.parse(a)) / 1000));
  if (s < 60) return `${s} s`;
  const m = Math.floor(s / 60);
  return m < 60 ? `${m} min ${String(s % 60).padStart(2, '0')} s` : `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, '0')} min`;
};
export const bundleRows = (bs: Bundle[] | undefined): BundleRow[] => (bs ?? []).map((b) => ({
  id: b.id, subject: b.subject ?? 'Unknown asset', subject_id: b.subject_id, status: b.status, runs: b.runs, cost: b.cost_usd ?? null,
  budget: b.budget_usd, started_at: b.started_at, finished_at: b.finished_at, took: took(b.started_at, b.finished_at), error: b.error, report_id: b.report_id,
}));
/** Plain error words for a deep dive's failure line. */
export const bundleWhy = (e: string | null) => {
  if (!e) return null;
  const m = /^(\d+) researcher\(s\) failed, (\d+) claims?/.exec(e);
  if (m) return `${m[1]} of the researchers failed; ${m[2] === '0' ? 'no claims came back' : `${m[2]} claims came back`}.`;
  const t = e.charAt(0).toUpperCase() + e.slice(1);
  return t.length > 120 ? `${t.slice(0, 117)}...` : t;
};

// AI sessions (runs), joined with their job for the asset name.
export type RunRow = {
  id: string; subject: string; model: string; who: string; kind: 'ai' | 'code'; status: string; steps: number | null; actions: number | null;
  claims: number | null; cost: number | null; started_at: string; took: string | null; error: string | null; prompt: string;
};
export const MODEL: Record<string, string> = { 'code:gate': 'Safety checks', 'claude-haiku-5-5': 'Claude Haiku 5.5', 'deepseek-flash': 'DeepSeek Flash' };
const PROVIDER: [RegExp, string][] = [[/anthropic/i, 'Anthropic'], [/deepseek/i, 'DeepSeek'], [/openai/i, 'OpenAI'], [/gemini|google/i, 'Gemini']];
/** Plain error words (plain-language rule 6): cause first, the code last. */
export function errorWords(e: string | null): string | null {
  if (!e) return null;
  const who = PROVIDER.find(([re]) => re.test(e))?.[1] ?? 'The AI service';
  const code = Number(/\b(4\d\d|5\d\d)\b/.exec(e)?.[1] ?? 0);
  if ((code === 400 && /credit|balance/i.test(e)) || code === 402 || /insufficient balance|credit balance/i.test(e)) return `${who} is out of credit (error ${code || 402}).`;
  if (code === 401 || code === 403) return `${who} rejected the key (error ${code}).`;
  if (code === 404) return `${who} could not find the model (error 404).`;
  if (code === 408) return `${who} timed out (error 408).`;
  if (/quota|billing/i.test(e)) return `${who} is out of quota; check its plan and billing (error ${code || 429}).`;
  if (code === 429) return `${who} is getting too many requests (error 429).`;
  if (code === 529) return `${who} is overloaded (error 529).`;
  if (code >= 500) return `${who} had a service error (error ${code}).`;
  const t = e.replace(/^\w+Error:\s*/, '');
  return t.length > 100 ? `${t.slice(0, 97)}...` : t;
}
export const modelWord = (m: string) => MODEL[m] ?? (m.startsWith('code:') ? `Code: ${m.slice(5)}` : m);
export const runRows = (runs: Run[] | undefined, jobs: Job[] | undefined): RunRow[] => {
  const byJob = new Map((jobs ?? []).map((j) => [j.id, j]));
  return (runs ?? []).map((r) => {
    const j = byJob.get(r.job_id);
    const subj = (j?.subject ?? {}) as Record<string, unknown>;
    const code = r.model.startsWith('code:');
    const name = String(subj.name || '') || (subj.identifier ? short(String(subj.identifier)) : '');
    return {
      id: r.id, subject: name || (code ? 'An idea' : ''), model: r.model, who: modelWord(r.model), kind: code ? 'code' : 'ai', status: r.status,
      steps: code ? null : (r.turns ?? null), actions: code ? null : r.tool_calls, claims: r.evidence_rows, cost: code ? null : (r.cost_usd ?? null),
      started_at: r.started_at, took: took(r.started_at, r.finished_at), error: r.error, prompt: r.prompt_version,
    };
  });
};

// Claims (evidence).
export type ClaimRow = { id: string; claim: string; asset: string; stance: 'for' | 'against'; trust: string; reliability: string; domain: string | null; source_url: string | null; created_at: string; run_id: string; excerpt: string | null };
export const TRUST: Record<string, string> = { primary: 'Direct data', secondary: 'Reported by others', official: 'From the project itself', social: 'Social media', unknown: 'Unverified' };
const domain = (u: string | null) => { if (!u) return null; try { return new URL(u).hostname.replace(/^www\./, ''); } catch { return null; } };
export const claimRows = (ev: Evidence[] | undefined): ClaimRow[] => (ev ?? []).map((e) => {
  const s = e.subject ?? {};
  const asset = s.name || (s.identifier ? `${kindWord(s.kind)} ${short(s.identifier)}` : 'Unknown asset');
  return {
    id: String(e.id), claim: e.claim.charAt(0).toUpperCase() + e.claim.slice(1), asset, stance: e.supports ? 'for' : 'against',
    trust: TRUST[e.reliability ?? 'unknown'] ?? 'Unverified', reliability: e.reliability ?? 'unknown', domain: domain(e.source_url), source_url: e.source_url,
    created_at: e.created_at, run_id: e.run_id, excerpt: e.excerpt,
  };
});

/** Today in UTC, for "today's ratings". */
export const isTodayUtc = (iso: string, now = Date.now()) => iso.slice(0, 10) === new Date(now).toISOString().slice(0, 10);

/** Count rows by a key, largest first (side column tallies). */
export function tallyBy<T>(rows: T[], key: (r: T) => string | null): { key: string; n: number }[] {
  const m = new Map<string, number>();
  for (const r of rows) { const k = key(r); if (k !== null) m.set(k, (m.get(k) ?? 0) + 1); }
  return [...m.entries()].sort((a, b) => b[1] - a[1]).map(([k, n]) => ({ key: k, n }));
}
