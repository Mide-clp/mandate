/**
 * Counts beside a section's pages (the sidebar tree, the section tab strip, the More sheet), keyed by screen id.
 * The stage pages' come from /api/stages (what waits at each stage); Records' from /api/research/counts; on an older mandate without it the lists themselves are read (a capped
 * list prints "200+"), and only while `lists()` is true, so the shell never loads six lists on a page that hides them.
 * Call inside a component's init (it creates queries).
 */
import { useCounts, useSubjects, useCandidates, useBundles, useRuns, useEvidence } from '#lib/screens/research/query';
import { useStages } from '#lib/screens/stages/query';
import { FLOW, stationFigure } from '#lib/screens/stages/flow';

export function useNavCounts(on: () => boolean, lists: () => boolean = () => false) {
  const counts = useCounts(on);
  // The stage pages count what waits at each stage (Find new: found today), read from the cache the rail fills.
  const stages = useStages(() => false);
  const fallback = $derived(on() && lists() && counts.isError);
  const subjects = useSubjects(() => fallback);
  const candidates = useCandidates(() => fallback);
  const bundles = useBundles(() => fallback);
  const runs = useRuns(() => fallback);
  const evidence = useEvidence(() => fallback);
  const n = (exact: number | undefined, list: unknown[] | undefined, cap: number) => {
    if (exact !== undefined) return String(exact);
    if (!fallback || !list) return '';
    return list.length >= cap ? `${cap}+` : String(list.length);
  };
  const RESEARCHED = ['researched', 'watchlist', 'position', 'promoted'];
  return {
    get current(): Record<string, string> {
      const c = counts.data;
      const st: Record<string, string> = {};
      for (const s of stages.data?.stages ?? []) {
        const id = FLOW.find((f) => f.key === s.key)?.screen;
        const fig = stationFigure(s).n;
        if (id && id !== 'signoff' && fig > 0) st[id] = String(fig);
      }
      return {
        ...st,
        researched: n(c ? RESEARCHED.reduce((t, k) => t + (c.subjects_by_status[k] ?? 0), 0) : undefined, subjects.data?.filter((s) => RESEARCHED.includes(s.status)), 9999),
        subjects: n(c?.subjects, subjects.data, 200),
        candidates: n(c?.candidates, candidates.data, 200),
        signoff: c?.signoff ? String(c.signoff) : '',
        bundles: n(c?.bundles, bundles.data, 100),
        runs: n(c?.runs, runs.data, 50),
        evidence: n(c?.evidence, evidence.data, 200),
      };
    },
  };
}
