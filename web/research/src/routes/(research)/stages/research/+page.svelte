<script lang="ts">
  /*
    Deep research (stage pages, 12 Oct 2026; wireframe docs/design/wireframes/stages.md). The stage rail, the lede, the
    Deep research switch and its counts, and what one deep dive costs; then what runs now (each with its step track
    from the queue), what is queued, what stopped or was interrupted (in the honest words the detail page uses) and
    what finished this week with its cost. GET /api/stages/research and, for the step tracks, GET /api/queue.
    A finished row carries its asset's thesis state (ThesisChip, from GET /api/thesis/states), linking to its thesis.
  */
  import StagePage from '#lib/screens/stages/StagePage.svelte';
  import StepTrack from '#lib/screens/queue/StepTrack.svelte';
  import { useQueue } from '#lib/screens/queue/query';
  import { errorPlain } from '#lib/screens/detail/copy';
  import type { StageItem } from '#lib/screens/stages/api';
  import ThesisChip from '#lib/components/thesis/ThesisChip.svelte';
  import { useThesisStates } from '#lib/screens/thesis/query';

  const queue = useQueue();
  const stepsFor = (it: StageItem) => queue.data?.running.find((r) => r.links.deep_dive === `/research/deep-dives/${it.bundle_id}` || r.id === it.job_id)?.steps ?? [];
  const shape = (it: StageItem): StageItem => (it.state === 'failed' || it.state === 'interrupted' ? { ...it, why: errorPlain(it.error ?? it.why)?.line ?? it.why } : it);
  const theses = useThesisStates();
  const thesisOf = (sid: string) => theses.data?.find((t) => t.subject_id === sid)?.state ?? null;
  const tone = (it: StageItem) => (it.state === 'running' ? 'live' : it.state === 'done' ? 'ok' : it.state === 'failed' ? 'drop' : 'wait') as 'live' | 'ok' | 'drop' | 'wait';
</script>

<StagePage stage="research" title="Deep research" {shape} {tone}>
  {#snippet top(p)}
    {#if p.estimate}
      <p class="cost t-secondary" data-estimate>One deep dive costs <b>{p.estimate.text}</b>{#if p.estimate.typical}, from the last {p.estimate.samples} finished{/if}. Each row below shows what it spent.</p>
    {/if}
  {/snippet}
  {#snippet extra(it)}
    {#if it.state === 'running' && stepsFor(it).length}<div class="steps"><StepTrack steps={stepsFor(it)} /></div>{/if}
    {#if it.state === 'done' && it.subject_id && theses.data}<div class="thesis"><ThesisChip subjectId={it.subject_id} state={thesisOf(it.subject_id)} name={it.name} /></div>{/if}
  {/snippet}
</StagePage>

<style>
  .cost { margin: 0; padding: var(--size-3) var(--size-4); border-left: 2px solid var(--fg); color: var(--fg-muted); }
  .cost b { color: var(--fg); font-weight: 500; }
  .steps { padding-top: var(--size-2); }
  .thesis { padding-top: var(--size-1); }
</style>
