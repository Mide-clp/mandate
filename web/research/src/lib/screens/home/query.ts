/** Home queries and mutations (stack skill thunks): GET /api/needs_you, GET /api/digest, GET /api/money/home and the Needs you verbs. */
import { putBudgets } from '#lib/api/settings';
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getNeedsYou, getDigest, putSubjectStatus, postLater, releaseProvider, getPulse, getReport, getBackup, listProviders, api, type NeedsYou, type Decision, type UndoTicket } from '#lib/api';
import { cleared } from './cleared.svelte';
import { decided } from './decided.svelte';

export { useMoneyHome } from '#lib/shell/query';

const rowKey = (r: Pick<Decision, 'kind' | 'entity_id'>) => `${r.kind}:${r.entity_id}`;
const markDecided = (r: Decision) => decided.mark(r);
const forget = (r: Decision) => decided.forget(r);
/** Undo brings a decided row back; it must not be filtered as just decided. */
export const forgetDecision = forget;

export const useNeedsYou = () => createQuery(() => {
  void decided.version; // tracked: a mark or forget re-evaluates these options, and the new select re-runs
  return { queryKey: keys.needs_you.all(), queryFn: getNeedsYou, select: (d: NeedsYou) => decided.filter(d) };
});
export const useDigest = () => createQuery(() => ({ queryKey: keys.digest.since(null), queryFn: () => getDigest(null) }));

/** After the operator's own action: refetch the queue and set the cleared flag when it came back empty. */
async function settle(qc: ReturnType<typeof useQueryClient>, extra: (readonly unknown[])[] = []) {
  await Promise.all([keys.needs_you.all(), ...extra].map((k) => qc.invalidateQueries({ queryKey: [...k] })));
  const d = qc.getQueryData<NeedsYou>(keys.needs_you.all());
  if (d && d.rows.length === 0) cleared.at = new Date().toISOString();
}

/** Promote and Veto: rung 1, pessimistic, soft state server-side with an undo token; the row leaves on the response. */
export const useSubjectVerb = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: async ({ row, status }: { row: Decision; status: 'watchlist' | 'vetoed' }) => {
      const t0 = performance.now();
      const ticket: UndoTicket = (await putSubjectStatus(row.entity_id, status)) ?? {};
      return { ticket, rtt: performance.now() - t0 };
    },
    onSuccess: (_d: { ticket: UndoTicket; rtt: number }, { row }: { row: Decision; status: 'watchlist' | 'vetoed' }) => {
      // Remove it from the cache too: select is memoised on structurally equal data, so a stale refetch that still
      // lists the row would otherwise reuse the old selected result.
      markDecided(row);
      qc.setQueryData<NeedsYou>(keys.needs_you.all(), (d) => (d ? { ...d, rows: d.rows.filter((r) => rowKey(r) !== rowKey(row)) } : d));
      return settle(qc, [keys.subject.all(), keys.digest.all()]);
    },
  }));
};

/** Later: rung 0, optimistic; the row leaves at once. If the request fails only that row comes back, at its old
 * place (restoring the whole earlier list would also resurrect rows removed in the meantime). */
export const useLater = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: (row: Decision) => postLater(row.kind, row.entity_id),
    onMutate: async (row: Decision) => {
      await qc.cancelQueries({ queryKey: keys.needs_you.all() });
      markDecided(row);
      const before = qc.getQueryData<NeedsYou>(keys.needs_you.all());
      const index = before ? before.rows.findIndex((r) => rowKey(r) === rowKey(row)) : -1;
      if (before) qc.setQueryData<NeedsYou>(keys.needs_you.all(), { ...before, rows: before.rows.filter((r) => rowKey(r) !== rowKey(row)) });
      return { index };
    },
    onError: (_e: unknown, row: Decision, ctx: { index: number } | undefined) => {
      forget(row);
      qc.setQueryData<NeedsYou>(keys.needs_you.all(), (now) => {
        if (!now || now.rows.some((r) => rowKey(r) === rowKey(row))) return now;
        const rows = [...now.rows];
        rows.splice(Math.min(Math.max(ctx?.index ?? 0, 0), rows.length), 0, row);
        return { ...now, rows };
      });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: keys.needs_you.all() }),
  }));
};

/** Release now: rung 2, from the RELEASE PROVIDER dialog. */
export const useRelease = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: (row: Decision) => releaseProvider(row.entity_id), onSuccess: () => settle(qc, [keys.provider.all()]) }));
};

/** Raise to $x: rung 2 up to twice the cap (forms skill), from the BUDGET dialog; writes the budgets row the worker
 *  stops at (PUT /api/settings/budgets, validated and in the settings history). */
export const useRaiseBudget = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: (to: string) => putBudgets({ daily_usd: String(Number(to)) }), onSuccess: () => settle(qc, [keys.settings.all(), keys.spend.all()]) }));
};

/** Open positions and the book's daily curve moved to the Portfolio screen's module (shared with Home). */
export { usePositions, useBookHistory } from '#lib/screens/portfolio/query';

/** The 24 hour pulse and 14 day series; refetched with the digest by the bridge's spend and digest keys. */
/** The nightly backup's status for Mandate now (read only; the core reads the file scripts/backup.sh writes). */
export const useBackup = () => createQuery(() => ({ queryKey: ['backup'] as const, queryFn: getBackup, staleTime: 300_000, retry: false }));
export const usePulse = () => createQuery(() => ({ queryKey: keys.spend.one('pulse'), queryFn: () => getPulse(24, 14), staleTime: 60_000 }));

/** The selected find's latest report (thesis, case against, evidence): GET /api/subjects/{id} lists the subject's own
 * reports (the reports list endpoint ignores subject_id), then GET /api/reports/{id} brings the detail. Cached per
 * subject, so turning back to a find is instant. */
export const useCase = (subjectId: () => string | null) => createQuery(() => ({
  queryKey: keys.report.one(`case:${subjectId() ?? ''}`),
  enabled: !!subjectId(),
  staleTime: 300_000,
  queryFn: async () => {
    const id = subjectId()!;
    const s = await api.get<{ subject?: { identifier?: string | null; chain?: string | null; url?: string | null; kind?: string }; reports: { id: string; created_at: string; summary?: string; score_total?: number | null; confidence?: number | null }[] }>(`/api/subjects/${encodeURIComponent(id)}`);
    const list = [...(s.reports ?? [])].sort((a, b) => b.created_at.localeCompare(a.created_at));
    if (!list.length) return null;
    return { item: list[0], detail: await getReport(list[0].id), subject: s.subject ?? null };
  },
}));

/** AI services and whether each is usable. */
export const useProviders = () => createQuery(() => ({ queryKey: keys.provider.all(), queryFn: listProviders, staleTime: 30_000 }));
