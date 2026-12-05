<!--
  RetryStep: Try this step again for one deep dive or one AI session (core/internal/api/retry.go). It reads the core's
  preview (why it stopped, what a retry redoes and keeps, the expected cost and the AI state), and on the button reads
  it again so the confirm never quotes a stale cost. The confirm is rung 2 (it spends money): ConfirmDialog in plain
  words, "Not now" focused, and only "Run it again" sends POST. The answer's sentence is the toast, with Undo while the
  job has not started (the panel keeps an Undo too); the preview is then read every 4 s until the step finishes, which
  is the live progress. A step that cannot run answers in a toast, never a dialog with nothing to confirm.
  Props: target (bundle or run), id, compact (Activity's detail panel), preload (read the preview on mount; Activity
  reads it only when asked, so a list of sessions does not fan out one read per row).
-->
<script lang="ts">
  import { useQueryClient } from '@tanstack/svelte-query';
  import { toast } from 'svelte-sonner';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import { ApiError } from '#lib/api';
  import RetryPanel from './RetryPanel.svelte';
  import { useRetryPreview, fetchRetryPreview, useRetry, useUndoRetry } from './query';
  import type { RetryPreview, RetryTarget } from './api';

  let { target, id, compact = false, preload = true }: { target: RetryTarget; id: string; compact?: boolean; preload?: boolean } = $props();

  const qc = useQueryClient();
  let queued = $state(false);
  const q = useRetryPreview(() => target, () => id, () => preload || queued);
  const preview = $derived<RetryPreview | null>(q.data ?? null);
  const retry = useRetry();
  const undoer = useUndoRetry();
  let asking = $state(false);
  let shown = $state<RetryPreview | null>(null);
  let open = $state(false);

  const words = (e: unknown) => {
    const m = (e as Error)?.message ?? '';
    return m ? m.replace(/\.$/, '') : 'Mandate did not answer';
  };

  async function ask() {
    if (asking) return;
    asking = true;
    try {
      const p = await fetchRetryPreview(qc, target, id);
      if (!p.retryable) { toast(p.blocked ?? 'There is nothing to run again.'); return; }
      shown = p;
      open = true;
    } catch (e) {
      toast(`Could not check this step: ${words(e)}.`);
    } finally {
      asking = false;
    }
  }

  async function confirm() {
    const p = shown!;
    const res = await retry.mutateAsync({ target, id, step: target === 'bundle' ? p.step : undefined, role: target === 'bundle' ? p.role : undefined, bundleId: p.bundle_id });
    queued = true;
    toast(res.message, res.preview.pending?.undoable ? { duration: 8000, action: { label: 'Undo', onClick: () => undo(res.retry.id) } } : { duration: 6000 });
  }

  function undo(retryId: string) {
    undoer.mutate({ retryId, target, id, bundleId: preview?.bundle_id ?? shown?.bundle_id }, {
      onSuccess: (r) => toast(r.message),
      onError: (e) => toast(e instanceof ApiError && e.status === 409 ? `Too late to undo. ${words(e)}.` : `Could not take it back: ${words(e)}.`),
    });
  }
</script>

<RetryPanel {preview} {compact} {asking} undoing={undoer.isPending} onretry={ask} onundo={undo} />
{#if shown && open}
  <ConfirmDialog bind:open key="retry" kind="TRY AGAIN" title={shown.title ?? 'Run this step again?'} body={[shown.sentence, ...shown.lines].filter(Boolean).join(' ')}
    backOut="Not now" confirm={shown.confirm ?? 'Run it again'} variant="primary" pendingLabel="Queueing..." onconfirm={confirm} />
{/if}
