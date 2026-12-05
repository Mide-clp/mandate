/**
 * In-app notifications (core/internal/notify, migration 0042; operator, 15 Oct 2026: "could we add in App notification
 * section, and also the alert section isn't robust"). Kept beside the screen so parallel branches never edit #lib/api.
 * Every sentence comes from the core; the console formats times only. Writes go through api.post and api.put, so they
 * carry the sign-in like every other write.
 */
import { api } from '#lib/api';

export type Severity = 'needs_you' | 'worth_knowing' | 'fyi';

/** One row of GET /api/notifications. A grouped row (group_key set) counts the burst it folded in. */
export type Note = {
  id: string; seq: number; kind: string; kind_label: string; severity: Severity; title: string; body: string;
  href: string | null; subject_id: string | null; subject_label: string | null; entity: string | null; entity_id: string | null;
  group_key: string | null; count: number; first_at: string; last_at: string;
  read_at: string | null; acted_at: string | null; resolved_at: string | null; source_alert_id: string | null;
  payload: Record<string, unknown> | null;
  /** The app that wrote the row and the Notification Center group it files under (D37); absent from an older core. */
  app?: string; scope?: NoteScope;
};
/** What the filters match on every page (the page only; the bell carries none): Select all matching and the Mark all
 *  read confirm read it. max_seq pins a select all matching to the rows that existed when it was made. */
export type NoteMatching = { total: number; unread: number; open: number; max_seq: number };
export type NotePage = { rows: Note[]; next_before: number | null; matching?: NoteMatching };
/** GET /api/notifications/count: the bell counts unread needs you plus worth knowing; fyi is the page's only. */
export type NoteCount = { unread: number; needs_you: number; worth_knowing: number; fyi: number; top: Severity | null; by_app?: Partial<Record<NoteScope, number>> };
/** The Notification Center's groups (D37): every app's rows, and the platform's own. */
export type NoteScope = 'research' | 'meme' | 'platform';

/** The filters the list and Mark all read share (state: all, unread, or open = not done and not resolved). */
export type NoteFilter = {
  severity?: Severity[]; kind?: string[]; state?: 'all' | 'unread' | 'open'; subject?: string; list?: string;
  before?: number; from?: string; to?: string; bell?: boolean; limit?: number;
  /** The Notification Center's groups; set, the core reads every app's rows (D37). app: research (the default), meme or all. */
  scope?: NoteScope[]; app?: 'research' | 'meme' | 'all';
};

export function query(f: NoteFilter = {}): string {
  const p = new URLSearchParams();
  if (f.severity?.length) p.set('severity', f.severity.join(','));
  if (f.kind?.length) p.set('kind', f.kind.join(','));
  if (f.state && f.state !== 'all') p.set('state', f.state);
  if (f.subject) p.set('subject', f.subject);
  if (f.list) p.set('list', f.list);
  if (f.before) p.set('before', String(f.before));
  if (f.from) p.set('from', f.from);
  if (f.to) p.set('to', f.to);
  if (f.bell) p.set('bell', '1');
  if (f.limit) p.set('limit', String(f.limit));
  if (f.scope?.length) p.set('scope', f.scope.join(','));
  else if (f.app && f.app !== 'research') p.set('app', f.app);
  const s = p.toString();
  return s ? `?${s}` : '';
}

/** One kind in the Notify me grid: its words, its group and usual severity, and the two switches. */
export type NotePref = {
  kind: string; label: string; group: string; severity: Severity; event?: string; help: string; in_app: boolean; external: boolean;
};
/** Whether anything outside the console can send yet (alerts_channel), with the core's sentence. */
export type NoteChannel = { value: string; connected: boolean; note: string };
export type NotePrefs = { kinds: NotePref[]; channel: NoteChannel };
export type PrefChange = { kind: string; in_app?: boolean; external?: boolean };

export const listNotes = (f: NoteFilter = {}) => api.get<NotePage>(`/api/notifications${query(f)}`);
export const getNoteCount = () => api.get<NoteCount>('/api/notifications/count');
/** Every app's unread, split by group (by_app): the bells and the Notification Center read this one. */
export const getPlatformNoteCount = () => api.get<NoteCount>('/api/notifications/count?app=all');
export const postRead = (id: string) => api.post<{ id: string; read: boolean }>(`/api/notifications/${encodeURIComponent(id)}/read`, {});
export const postDone = (id: string) => api.post<{ id: string; done: boolean }>(`/api/notifications/${encodeURIComponent(id)}/done`, {});
export const postReadAll = (f: NoteFilter = {}) => api.post<{ read: number }>(`/api/notifications/read-all${query({ ...f, bell: false, before: undefined })}`, {});
/** POST /api/notifications/bulk: at most BULK_CAP ids, or every row a filter matches (before pins it), never both. */
export const BULK_CAP = 500;
export type BulkAction = 'read' | 'done';
export type Bulk = { action: BulkAction; ids: string[] } | { action: BulkAction; filter: NoteFilter };
export function bulkBody(b: Bulk): Record<string, unknown> {
  if ('ids' in b) return { action: b.action, ids: b.ids };
  const p = new URLSearchParams(query({ ...b.filter, bell: false, limit: undefined }).slice(1));
  return { action: b.action, filter: Object.fromEntries(p) };
}
export const postBulk = (b: Bulk) => api.post<{ action: BulkAction; count: number; requested?: number }>('/api/notifications/bulk', bulkBody(b));
export const getNotePrefs = () => api.get<NotePrefs>('/api/notification-prefs');
export const putNotePrefs = (prefs: PrefChange[]) => api.put<NotePrefs>('/api/notification-prefs', { prefs });
/**
 * The paper policy's prompt (migration 0057): Accept is the operator's own buy through the same policy and caps
 * (core/internal/trading AcceptPrompt), Dismiss closes it unbought. Both resolve the notification in the core.
 */
export const postPromptDecision = (authorizationId: string, decision: 'accept' | 'dismiss') =>
  api.post<Record<string, unknown>>(`/api/trading/authorizations/${encodeURIComponent(authorizationId)}/${decision}`, {});
