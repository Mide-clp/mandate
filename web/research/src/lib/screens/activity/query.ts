/**
 * Activity queries and the few writes the screens offer (stack skill thunks).
 * GET /api/activity sits under the job key, so the SSE bridge's job, run and provider events (it queues ['job'] for
 * every job event) refresh it without a second socket; it also polls every 15 s while anything runs, so cost so far
 * keeps moving between events. The wire merges GET /api/tape with the narrated rows the stream delivers after it.
 */
import { createQuery, createMutation, useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { tape } from '#lib/events/store.svelte';
import {
  getActivity, getTape, getReadMarker, putReadMarker, releaseProvider, pauseProvider, listPortfolios, listHoldings,
  type Activity, type Tape, type TapeRow,
} from '#lib/api';
import type { WireRow } from './copy';

export const activityKey = () => keys.job.list({ view: 'activity' });
export const useActivity = () => createQuery(() => ({
  queryKey: activityKey(), queryFn: getActivity, staleTime: 10_000,
  refetchInterval: (q: { state: { data?: Activity } }) => ((q.state.data?.running.length ?? 0) > 0 ? 15_000 : 60_000),
}));

export const useTape = (opts: () => { since?: string | null; until?: string | null; tab?: 'priority' | null }) => createQuery(() => {
  const o = opts();
  return { queryKey: keys.tape.list({ since: o.since ?? null, until: o.until ?? null, tab: o.tab ?? null }), queryFn: () => getTape(o), staleTime: 60_000 };
});

export const useReadMarker = () => createQuery(() => ({ queryKey: keys.read_marker.all(), queryFn: getReadMarker, staleTime: 60_000 }));

/** Mark all read (narration skill): sets the marker to now at once; the wire's divider moves on the refetch. */
export const useMarkRead = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: () => putReadMarker(new Date().toISOString()),
    onSuccess: () => Promise.all([qc.invalidateQueries({ queryKey: keys.read_marker.all() }), qc.invalidateQueries({ queryKey: keys.tape.all() }), qc.invalidateQueries({ queryKey: keys.digest.all() })]),
  }));
};

export const useRelease = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: (provider: string) => releaseProvider(provider), onSuccess: () => qc.invalidateQueries({ queryKey: keys.job.all() }) }));
};
export const usePause = () => {
  const qc = useQueryClient();
  return createMutation(() => ({ mutationFn: (provider: string) => pauseProvider(provider, 60), onSuccess: () => qc.invalidateQueries({ queryKey: keys.job.all() }) }));
};

/** Open positions for the ticker: one query across the tracked portfolios. */
export const useTickerBook = () => createQuery(() => ({
  queryKey: keys.portfolio.list({ open: true, view: 'ticker' }),
  queryFn: async () => {
    const ps = (await listPortfolios()).filter((p) => p.open_positions > 0);
    const all = await Promise.all(ps.map((p) => listHoldings(p.id)));
    return all.flat().filter((h) => h.qty > 0).sort((a, b) => (b.value ?? 0) - (a.value ?? 0));
  },
  staleTime: 60_000,
}));

/** Newest first; each burst keeps its rows for the disclosure. */
export function serverRows(t: Tape | undefined): WireRow[] {
  return (t?.rows ?? []).map((r) => ({ ...r, key: `t${r.seq ?? r.at}${r.burst ? `b${r.burst}` : ''}` })).reverse();
}

/** Narrated stream rows newer than the newest server row, newest first. `arrived` marks rows that came in after the
 * page mounted, which are the only ones allowed to enter with motion. */
export function liveRows(after: number, mountedAt: number, unreadAfter: number | null): WireRow[] {
  const out: WireRow[] = [];
  for (const e of tape.events) {
    if (e.seq <= after) break;
    const m = e as unknown as Record<string, unknown>;
    const sentence = typeof m.sentence === 'string' ? m.sentence : '';
    if (!sentence) continue;
    const at = e.ts;
    const row: TapeRow = {
      seq: e.seq, actor: String(m.actor ?? ''), verb: String(m.verb ?? ''), sentence, detail: typeof m.detail === 'string' ? m.detail : undefined,
      cost: String(m.cost ?? ''), duration: String(m.duration ?? ''), at, unread: unreadAfter === null || Date.parse(at) > unreadAfter, burst: 0,
      entity: e.entity, entity_id: e.entity_id, error: m.error === true,
    };
    out.push({ ...row, key: `s${e.seq}`, live: true, arrived: Date.parse(at) >= mountedAt ? Date.parse(at) : undefined });
  }
  return out;
}

export const maxSeq = (rows: WireRow[]) => rows.reduce((m, r) => Math.max(m, r.seq ?? 0, ...(r.rows ?? []).map((x) => x.seq ?? 0)), 0);
