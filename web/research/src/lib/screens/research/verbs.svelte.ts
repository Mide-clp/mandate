/**
 * Row verbs on the asset lists (/research, /assets): Watch and Reject on one row or a selection, through the same
 * soft-state endpoint and undo ticket as Home's queue. Pessimistic: the row moves to its new group when the refetch
 * lands, leaving with rowOut and arriving with rowIn (the Table animates rows the operator acted on). One toast per
 * action, with Undo while the server's window is open. Open and Open source page navigate. Call during component init.
 */
import { goto } from '$app/navigation';
import { toast } from 'svelte-sonner';
import { postUndo, ApiError, watchedWords, type UndoTicket } from '#lib/api';
import { useStatusVerb, type SubjectRow } from './query';

export function assetVerbs() {
  const verb = useStatusVerb();
  let pending = $state<Record<string, string>>({});
  let moving = $state<string[]>([]);

  async function decide(rows: SubjectRow[], status: 'watchlist' | 'vetoed') {
    const action = status === 'watchlist' ? 'watch' : 'reject';
    pending = { ...pending, ...Object.fromEntries(rows.map((r) => [r.id, action])) };
    moving = [...moving, ...rows.map((r) => r.id)];
    const tokens: string[] = [];
    let first: UndoTicket | null = null;
    let failed = 0;
    let ms = 7000;
    await Promise.all(rows.map(async (r) => {
      try { const { ticket } = await verb.mutateAsync({ id: r.id, status }); first ??= ticket; if (ticket.undo_token) tokens.push(ticket.undo_token); if (ticket.undo_ms) ms = Math.min(ms, ticket.undo_ms); }
      catch { failed += 1; }
    }));
    pending = Object.fromEntries(Object.entries(pending).filter(([k]) => !rows.some((r) => r.id === k)));
    const what = rows.length === 1 ? rows[0].name : `${rows.length} assets`;
    if (failed === rows.length) { toast(`Could not ${action} ${what}. Mandate did not answer; nothing changed.`); return; }
    const done = status === 'watchlist' ? watchedWords(what, first) : `Rejected ${what}.`;
    const note = failed ? ` ${failed} did not go through.` : '';
    if (!tokens.length) { toast(done + note); return; }
    toast(done + note, {
      duration: Math.max(4000, ms - 250),
      action: { label: 'Undo', onClick: async () => {
        try { await Promise.all(tokens.map((t) => postUndo(t))); moving = [...moving, ...rows.map((r) => r.id)]; toast(`Undone. ${what} ${rows.length === 1 ? 'is' : 'are'} back where ${rows.length === 1 ? 'it was' : 'they were'}.`); }
        catch (e) { toast(e instanceof ApiError && e.status === 409 ? 'Too late to undo.' : `Undo failed: ${(e as Error).message}.`); }
      } },
    });
    setTimeout(() => { moving = moving.filter((k) => !rows.some((r) => r.id === k)); }, 8000);
  }

  function run(action: string, rows: SubjectRow[]) {
    const r = rows[0];
    if (!r) return;
    if (action === 'open') goto(`/research/assets/${r.id}`);
    else if (action === 'source' && r.url) window.open(r.url, '_blank', 'noopener');
    else if (action === 'watch') decide(rows, 'watchlist');
    else if (action === 'reject') decide(rows, 'vetoed');
  }

  return { get pending() { return pending; }, get moving() { return moving; }, run };
}
