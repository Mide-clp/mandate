/**
 * Portfolio thunks added in M7, kept beside the screen (as watchlist/api.ts is) so parallel branches never edit the
 * same lines of src/lib/api/index.ts: removals that answer with an undo ticket, the undo itself, the stored price
 * series thinned by the core, and the moon target and invalidation edits with their history.
 */
import { api } from '#lib/api';
import { apiFetch } from '#lib/api/fetch';
import type { PricePoint } from '#lib/api';

/** A removal the core keeps for a short window; POST /api/portfolio/undo/{token} puts it back. */
export type UndoTicket = { undo_token: string; undo_ms: number; undo_until: string };
/** One edit to the moon target or the invalidation text, newest first. */
export type MetaEdit = { field: 'moon_target' | 'invalidation_price'; from: string | number | null; to: string | number; ts: string };

const seg = (s: string) => encodeURIComponent(s);
const pq = (pid: string) => `portfolioId=${encodeURIComponent(pid)}`;

export const removeLogLine = (id: number) => apiFetch<UndoTicket & { adjusted: number }>(`/api/portfolio/log/${id}`, { method: 'DELETE' });
export const removePosition = (pid: string, subject: string) =>
  apiFetch<UndoTicket & { removed_entries: number }>(`/api/portfolio/holdings/${seg(subject)}?${pq(pid)}`, { method: 'DELETE' });
export const postBookUndo = (token: string) => api.post<{ kind: string; label: string }>(`/api/portfolio/undo/${seg(token)}`, {});
export const getPriceSeries = (subject: string, points: number) => api.get<PricePoint[]>(`/api/portfolio/price-history/${seg(subject)}?points=${points}`);
export const putMeta = (subject: string, body: { moon_target?: string; invalidation_price?: string }) =>
  api.put<{ subject_id: string }>(`/api/portfolio/assets/${seg(subject)}/meta`, body);
export const getMetaHistory = (subject: string) => api.get<MetaEdit[]>(`/api/portfolio/assets/${seg(subject)}/meta-history`);
