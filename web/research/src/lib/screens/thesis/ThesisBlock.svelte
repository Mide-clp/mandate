<!--
  ThesisBlock: the asset's thesis read and decided in one place, shared by the asset page and the watchlist's coin
  panel. Reads GET /api/subjects/{id}/thesis and renders ThesisCard; Accept, Reject, Build and Build again each ask
  first in a ConfirmDialog (Build names what it usually costs and the Portfolio jobs budget that pays, and queues in
  your lane through POST /api/thesis/build; Build again on an out of date version sends rebuild_of, so the core writes
  a proposed successor for that version's scope), then say what happened in a toast.
  Props: subjectId, name (for the dialogs), compact (the coin panel), headingLevel.
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import { ConfirmDialog } from '#lib/components';
  import ThesisCard from '#lib/components/thesis/ThesisCard.svelte';
  import { useSubjectThesis, useThesisWrites } from './query';
  import type { ThesisVersion } from './api';
  import { day } from './words';
  import { who } from '#lib/mandate/me.svelte';

  let { subjectId, name, compact = false, headingLevel = 3 }: { subjectId: string; name: string; compact?: boolean; headingLevel?: 3 | 4 } = $props();

  const q = useSubjectThesis(() => subjectId);
  const writes = useThesisWrites();
  const view = $derived(q.data && q.data.subject_id === subjectId ? q.data : null);
  type Ask = { kind: 'accept' | 'reject' | 'rebuild'; v: ThesisVersion } | { kind: 'build' };
  let ask = $state<Ask | null>(null);
  let open = $state(false);
  const busy = $derived(writes.accept.isPending ? 'accept' : writes.reject.isPending ? 'reject' : writes.build.isPending ? 'build' : writes.rebuild.isPending ? 'rebuild' : null);
  const cur = $derived(view?.current ?? null);

  const copy = $derived.by(() => {
    if (!ask || !view) return null;
    if (ask.kind === 'accept') return {
      kind: 'THESIS', title: `Accept version ${ask.v.version} of ${name}'s thesis?`,
      body: cur ? `It replaces version ${cur.version}, which stays in the history, and the nightly check reads its conditions from tonight. Nothing is bought or sold.`
        : 'The nightly check reads its conditions from tonight. Nothing is bought or sold.',
      confirm: `Accept version ${ask.v.version}`, back: 'Not yet', pending: 'Accepting...', variant: 'primary' as const,
    };
    if (ask.kind === 'reject') return {
      kind: 'THESIS', title: `Reject version ${ask.v.version} of ${name}'s thesis?`,
      body: cur ? `It is closed and kept in the history; version ${cur.version} stays and keeps being checked.` : 'It is closed and kept in the history; the asset has no thesis until the next one is built.',
      confirm: 'Reject it', back: 'Keep it waiting', pending: 'Rejecting...', variant: 'neutral' as const,
    };
    const cost = view.estimate.typical ? `It usually costs ${view.estimate.text}, from the last ${view.estimate.samples} builds.` : 'Its cost is not sized yet.';
    if (ask.kind === 'rebuild') return {
      kind: 'THESIS BUILD', title: `Build ${name}'s thesis for ${ask.v.scope} again?`,
      body: `Queues a thesis build in your queue from the newest research${ask.v.stale ? ` (${day(ask.v.stale.report_at)})` : ''}: it writes a proposed version beside version ${ask.v.version}, which stays active and checked until you accept the new one. ${cost} ${view.budget.sentence}`,
      confirm: 'Build again', back: 'Not now', pending: 'Queuing...', variant: 'primary' as const,
    };
    return {
      kind: 'THESIS BUILD', title: `${view.build_label ?? 'Build the thesis'} for ${name}?`,
      body: `Queues a thesis build in your queue: one AI pass writes the claim and its invalidation conditions from the facts and the latest research, and the desk checks them before anything is saved. ${cost} ${view.budget.sentence}`,
      confirm: view.build_label ?? 'Build the thesis', back: 'Not now', pending: 'Queuing...', variant: 'primary' as const,
    };
  });

  function start(a: Ask) { ask = a; open = true; }
  async function confirm() {
    const a = ask;
    if (!a) return;
    if (a.kind === 'accept') { await writes.accept.mutateAsync({ id: a.v.id, sid: subjectId }); toast(`Version ${a.v.version} of ${name}'s thesis is active; the nightly check reads it from tonight.`); }
    else if (a.kind === 'reject') { await writes.reject.mutateAsync({ id: a.v.id, sid: subjectId }); toast(`Rejected version ${a.v.version} of ${name}'s thesis.`); }
    else if (a.kind === 'rebuild') { await writes.rebuild.mutateAsync({ id: a.v.id, sid: subjectId }); toast(`Rebuild queued for ${name}; the new version waits here for you to accept it.`); }
    else { await writes.build.mutateAsync({ sid: subjectId }); toast(`Thesis build queued for ${name}; it shows here when it lands.`); }
  }
</script>

<ThesisCard {view} pending={q.isPending} error={q.isError && !view ? (who.admin ? `Its thesis did not load: ${(q.error as Error)?.message ?? 'no response'}.` : 'Mandate could not load the thesis just now. Try again in a minute.') : undefined}
  {name}
  onretry={() => q.refetch()} {compact} href={`/research/coin/${subjectId}#thesis`} {busy} {headingLevel}
  onaccept={(v) => start({ kind: 'accept', v })} onreject={(v) => start({ kind: 'reject', v })} onbuild={() => start({ kind: 'build' })}
  onrebuild={(v) => start({ kind: 'rebuild', v })} />

{#if copy}
  <ConfirmDialog bind:open key={`thesis-${ask?.kind}`} kind={copy.kind} title={copy.title} body={copy.body} backOut={copy.back} confirm={copy.confirm}
    variant={copy.variant} pendingLabel={copy.pending} onconfirm={confirm} />
{/if}
