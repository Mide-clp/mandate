<script lang="ts">
  /*
    Verdict (stage pages, 12 Oct 2026; wireframe docs/design/wireframes/stages.md). The stage rail, the lede, the Verdict
    switch (scoring each finished report) and its counts; then finished research waiting for your call, each with Watch
    and Reject (the same verbs and undo as the Researched list), and this week's calls. GET /api/stages/verdict.
    Each row carries its asset's thesis state (ThesisChip, from GET /api/thesis/states), linking to its thesis.
  */
  import { Button } from '#lib/components';
  import StagePage from '#lib/screens/stages/StagePage.svelte';
  import { assetVerbs } from '#lib/screens/research/verbs.svelte';
  import type { SubjectRow } from '#lib/screens/research/query';
  import type { StageItem } from '#lib/screens/stages/api';
  import ThesisChip from '#lib/components/thesis/ThesisChip.svelte';
  import { useThesisStates } from '#lib/screens/thesis/query';

  const verbs = assetVerbs();
  const theses = useThesisStates();
  const thesisOf = (sid: string) => theses.data?.find((t) => t.subject_id === sid)?.state ?? null;
  const row = (it: StageItem) => ({ id: it.subject_id ?? it.id, name: it.name }) as SubjectRow;
  const tone = (it: StageItem) => (it.state === 'vetoed' ? 'drop' : it.state === 'watchlist' ? 'ok' : 'wait') as 'drop' | 'ok' | 'wait';
</script>

<StagePage stage="verdict" title="Verdict" {tone}>
  {#snippet actions(it)}
    {#if it.state === 'researched'}
      <Button size="sm" variant="primary" pending={verbs.pending[row(it).id] === 'watch'} pendingLabel="Watching..." data-verb="watch" onclick={() => verbs.run('watch', [row(it)])}>Watch</Button>
      <Button size="sm" variant="destructive" pending={verbs.pending[row(it).id] === 'reject'} pendingLabel="Rejecting..." data-verb="reject" onclick={() => verbs.run('reject', [row(it)])}>Reject</Button>
    {/if}
  {/snippet}
  {#snippet extra(it)}
    {#if it.subject_id && theses.data}<div class="thesis"><ThesisChip subjectId={it.subject_id} state={thesisOf(it.subject_id)} name={it.name} /></div>{/if}
  {/snippet}
</StagePage>

<style>
  .thesis { padding-top: var(--size-1); }
</style>
