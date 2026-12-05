<!--
  ThesisChip: an asset's thesis state as one small stamp on a research row (Thesis intact, Thesis at risk, Thesis
  broken, Thesis out of date, Thesis proposed, Thesis building, Thesis failed, No thesis), linking to the asset page's thesis block. The
  word is always there; the tone (the Chip's) only repeats it.
  Props: subjectId, state (a ThesisState; missing means the asset has no thesis and no build), name (for the link's
  accessible name).
  Hooks: [data-component="ThesisChip"][data-thesis-chip=<state>].
-->
<script lang="ts">
  import Chip from '../Chip.svelte';
  import type { ThesisState } from '#lib/screens/thesis/api';
  import { TONE } from '#lib/screens/thesis/words';

  let { subjectId, state, name }: { subjectId: string; state: ThesisState | null | undefined; name: string } = $props();
  const s = $derived<ThesisState>(state ?? 'none');
  const WORD: Record<ThesisState, string> = {
    active: 'Thesis intact', tripping: 'Thesis at risk', stale: 'Thesis out of date', broken: 'Thesis broken', proposed: 'Thesis proposed', building: 'Thesis building',
    failed: 'Thesis failed', none: 'No thesis', unlisted: 'No thesis', not_applicable: 'No thesis',
  };
</script>

<a class="tc" href={`/research/assets/${subjectId}#thesis`} data-component="ThesisChip" data-thesis-chip={s} aria-label={`${WORD[s]} for ${name}: open its thesis`}>
  <Chip tone={TONE[s]} dot={s === 'building'}>{WORD[s]}</Chip>
</a>

<style>
  .tc { display: inline-flex; padding: 2px; border-radius: var(--radius-md); text-decoration: none; }
  @media (hover: hover) { .tc:hover :global([data-component="Chip"]) { text-decoration: underline 1px; text-underline-offset: 2px; } }
</style>
