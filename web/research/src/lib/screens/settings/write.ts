/** Every settings write: run it, refresh what it touched, and say what changed in a toast whose Undo reverts that
 *  exact change through the history (POST /api/settings/history/{id}/revert), so Undo is right even after other
 *  writes. A refusal from the server is shown as its own sentence; it is the page's plain-language reason. */
import { toast } from 'svelte-sonner';
import { useQueryClient } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { ApiError } from '#lib/api';
import { revertChange, type Written } from '#lib/api/settings';

export function useSettingsWrite() {
  const qc = useQueryClient();
  const refresh = () => Promise.all([keys.settings.all(), keys.spend.all()].map((k) => qc.invalidateQueries({ queryKey: [...k] })));
  /** Runs fn; on success toasts `done` with Undo and returns the audit id; on a refusal returns the reason. */
  async function run<T>(fn: () => Promise<Written<T>>, done: string, undone = 'Undone. The previous value is back.'): Promise<{ ok: true; id: number; value: T } | { ok: false; error: string }> {
    try {
      const w = await fn();
      await refresh();
      toast(done, { duration: 7000, action: { label: 'Undo', onClick: async () => {
        try { await revertChange(w.audit_id); await refresh(); toast(undone); }
        catch (e) { toast(`Undo failed: ${e instanceof ApiError ? e.message : (e as Error).message}`); }
      } } });
      return { ok: true, id: w.audit_id, value: w.value };
    } catch (e) {
      return { ok: false, error: e instanceof ApiError ? e.message : 'Could not save. Check the connection and retry.' };
    }
  }
  return { run, refresh };
}
