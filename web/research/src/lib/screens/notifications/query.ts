/**
 * Notifications queries (stack skill thunks): the bell's count and drawer, the page's filtered list, and the Notify me
 * prefs. Every key sits under `notifications`, which the bridge invalidates on any notification.* event from the one
 * stream, so the bell moves without a second connection. Read, Mark done, the bulk marks and Mark all read are optimistic (rung 0:
 * snapshot, write the cache, restore on error, invalidate on settle). No formatting here.
 */
import { createQuery, createMutation, useQueryClient, type QueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { listNotes, getNoteCount, getPlatformNoteCount, postRead, postDone, postReadAll, postBulk, getNotePrefs, putNotePrefs, postPromptDecision, BULK_CAP, type NoteFilter, type NotePage, type NoteCount, type Note, type PrefChange, type Bulk } from './api';

const k = {
  count: () => keys.notifications.list({ count: true }),
  platform: () => keys.notifications.list({ count: 'all' }),
  bell: () => keys.notifications.list({ bell: true }),
  page: (f: NoteFilter) => keys.notifications.list({ page: f }),
  prefs: () => keys.notifications.list({ prefs: true }),
};

/** The bell's number. A slow poll backs up the stream (an event can be missed while the tab sleeps). */
export const useNoteCount = () => createQuery(() => ({ queryKey: k.count(), queryFn: getNoteCount, staleTime: 30_000, refetchInterval: 120_000, retry: false }));
/** Every app's unread, split by group: every bell on the platform and the Notification Center's tallies (D37). */
export const usePlatformNoteCount = () => createQuery(() => ({ queryKey: k.platform(), queryFn: getPlatformNoteCount, staleTime: 30_000, refetchInterval: 120_000, retry: false }));
/** The drawer: the 20 newest unread needs you and worth knowing, needs you first. Only fetched while it is open. */
export const useBell = (open: () => boolean) => createQuery(() => ({ queryKey: k.bell(), queryFn: () => listNotes({ bell: true }), enabled: open(), staleTime: 15_000, retry: false }));
export const useNotes = (f: () => NoteFilter, enabled: () => boolean = () => true) =>
  createQuery(() => ({ queryKey: k.page(f()), queryFn: () => listNotes(f()), enabled: enabled(), staleTime: 30_000, retry: false }));
export const useNotePrefs = () => createQuery(() => ({ queryKey: k.prefs(), queryFn: getNotePrefs, staleTime: 300_000, retry: false }));

const isPage = (v: unknown): v is NotePage => !!v && typeof v === 'object' && Array.isArray((v as NotePage).rows);
const isCount = (v: unknown): v is NoteCount => !!v && typeof v === 'object' && typeof (v as NoteCount).unread === 'number';
const counted = (n: Note) => n.severity !== 'fyi' && !n.read_at && !n.acted_at && !n.resolved_at;

/** Patch every cached page and the count, and return a restore function. */
function patch(qc: QueryClient, touch: (n: Note) => Note | null) {
  const snap = qc.getQueriesData({ queryKey: keys.notifications.all() });
  const dropped: Note[] = [];
  for (const [key, v] of snap) {
    if (!isPage(v)) continue;
    const json = JSON.stringify(key);
    // the drawer and the page's Unread view list unread rows only, so a read or done row leaves them
    const unreadOnly = json.includes('"bell":true') || json.includes('"state":"unread"');
    const rows: Note[] = [];
    for (const n of v.rows) {
      const next = touch(n);
      if (next === null) continue;
      if (counted(n) && !counted(next) && !dropped.some((d) => d.id === n.id)) dropped.push(n);
      if (unreadOnly && (next.read_at || next.acted_at)) continue;
      rows.push(next);
    }
    qc.setQueryData(key, { ...v, rows });
  }
  for (const [key, v] of snap) {
    if (!isCount(v) || !dropped.length) continue;
    const ny = Math.max(0, v.needs_you - dropped.filter((d) => d.severity === 'needs_you').length);
    const wk = Math.max(0, v.worth_knowing - dropped.filter((d) => d.severity === 'worth_knowing').length);
    const byApp = v.by_app ? { ...v.by_app } : undefined;
    if (byApp) for (const d of dropped) if (d.scope && byApp[d.scope]) byApp[d.scope] = Math.max(0, (byApp[d.scope] ?? 0) - 1);
    qc.setQueryData<NoteCount>(key, { ...v, needs_you: ny, worth_knowing: wk, unread: ny + wk, top: ny ? 'needs_you' : wk ? 'worth_knowing' : null, ...(byApp ? { by_app: byApp } : {}) });
  }
  return () => { for (const [key, v] of snap) qc.setQueryData(key, v); };
}
/** Whether a cached row falls under a filter (the fields the page sends; dates on last_at, as the core reads them). */
function matches(n: Note, f: NoteFilter): boolean {
  if (f.severity?.length && !f.severity.includes(n.severity)) return false;
  if (f.kind?.length && !f.kind.includes(n.kind)) return false;
  if (f.subject && n.subject_id !== f.subject) return false;
  if (f.before && n.seq >= f.before) return false;
  if (f.from && n.last_at < f.from) return false;
  if (f.to && n.last_at.slice(0, 10) > f.to) return false;
  if (f.state === 'unread' && (n.read_at || n.acted_at || n.resolved_at)) return false;
  if (f.state === 'open' && (n.acted_at || n.resolved_at)) return false;
  if (f.scope?.length && n.scope && !f.scope.includes(n.scope)) return false;
  return true;
}
const settle = (qc: QueryClient) => qc.invalidateQueries({ queryKey: keys.notifications.all() });

export const useMarkRead = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: (id: string) => postRead(id),
    onMutate: async (id: string) => { await qc.cancelQueries({ queryKey: keys.notifications.all() }); return patch(qc, (n) => (n.id === id ? { ...n, read_at: n.read_at ?? new Date().toISOString() } : n)); },
    onError: (_e, _id, restore) => restore?.(),
    onSettled: () => settle(qc),
  }));
};

export const useMarkDone = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: (id: string) => postDone(id),
    onMutate: async (id: string) => {
      await qc.cancelQueries({ queryKey: keys.notifications.all() });
      const now = new Date().toISOString();
      return patch(qc, (n) => (n.id === id ? { ...n, acted_at: now, read_at: n.read_at ?? now } : n));
    },
    onError: (_e, _id, restore) => restore?.(),
    // a done alert leaves the alert list too
    onSettled: () => Promise.all([settle(qc), qc.invalidateQueries({ queryKey: keys.watchlist.all() })]),
  }));
};

/** Mark all read under the filter the caller shows (the drawer: needs you and worth knowing). */
export const useMarkAllRead = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: (f: NoteFilter) => postReadAll(f),
    onMutate: async (f: NoteFilter) => {
      await qc.cancelQueries({ queryKey: keys.notifications.all() });
      const now = new Date().toISOString();
      return patch(qc, (n) => (!n.read_at && !n.acted_at && !n.resolved_at && matches(n, f) ? { ...n, read_at: now } : n));
    },
    onError: (_e, _f, restore) => restore?.(),
    onSettled: () => settle(qc),
  }));
};

/**
 * Mark many read or done in one call (the page's selection bar): ids, sent in calls of at most BULK_CAP, or every row a
 * filter matches (Select all matching). The rows leave the Unread view and the bell drops at once; an error restores.
 */
export const useBulk = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: async (b: Bulk) => {
      if (!('ids' in b)) return postBulk(b);
      let count = 0;
      for (let i = 0; i < b.ids.length; i += BULK_CAP) count += (await postBulk({ action: b.action, ids: b.ids.slice(i, i + BULK_CAP) })).count;
      return { action: b.action, count };
    },
    onMutate: async (b: Bulk) => {
      await qc.cancelQueries({ queryKey: keys.notifications.all() });
      const now = new Date().toISOString();
      const ids = 'ids' in b ? new Set(b.ids) : null;
      const hit = (n: Note) => (ids ? ids.has(n.id) : matches(n, (b as { filter: NoteFilter }).filter));
      return patch(qc, (n) => {
        if (!hit(n)) return n;
        if (b.action === 'read') return n.read_at ? n : { ...n, read_at: now };
        return n.acted_at ? n : { ...n, acted_at: now, read_at: n.read_at ?? now };
      });
    },
    onError: (_e, _b, restore) => restore?.(),
    onSettled: (_d, _e, b) => Promise.all([settle(qc), b.action === 'done' ? qc.invalidateQueries({ queryKey: keys.watchlist.all() }) : undefined]),
  }));
};

export const usePutPrefs = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: (changes: PrefChange[]) => putNotePrefs(changes),
    onSuccess: (data) => qc.setQueryData(k.prefs(), data),
    // in app off hides a kind from the bell and the page; the Alerts settings may have moved too
    onSettled: () => Promise.all([settle(qc), qc.invalidateQueries({ queryKey: keys.settings.all() })]),
  }));
};

/** Accept or Dismiss on the paper policy's prompt; the core resolves the row, so the lists refetch on settle. */
export const usePromptDecision = () => {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ note, decision }: { note: Note; decision: 'accept' | 'dismiss' }) =>
      postPromptDecision(String(note.payload?.authorization_id ?? ''), decision),
    onSettled: () => settle(qc),
  }));
};
