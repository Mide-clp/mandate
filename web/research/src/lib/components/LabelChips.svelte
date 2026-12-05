<!--
  LabelChips: a find's or an asset's labels (Meme, Protocol, Project, Layer 1 ...; the operator, 12 Oct 2026: "I want
  each discovered to have labels like meme, protocol, project") as small neutral Chips, in the taxonomy's order. Each
  chip names its meaning for a screen reader and on hover. Never interactive: the filter is LabelFilter.
  Props: labels (string[] from the core), max (the most shown; the rest become "+2"), decorative (inside a control whose
  accessible name already says the labels, such as a watchlist card: hidden from assistive tech, no list roles).
  Hooks: [data-component="LabelChips"], [data-label=<label>].
-->
<script lang="ts">
  import Chip from './Chip.svelte';
  import { sortLabels, LABEL_HELP, type Label } from '#lib/labels';
  let { labels, max = 4, decorative = false }: { labels: readonly string[] | null | undefined; max?: number; decorative?: boolean } = $props();
  const all = $derived(sortLabels(labels));
  const shown = $derived(all.slice(0, max));
  const more = $derived(all.length - shown.length);
</script>

{#if all.length}
  <span class="chips" data-component="LabelChips" role={decorative ? undefined : 'list'} aria-label={decorative ? undefined : 'Labels'} aria-hidden={decorative ? 'true' : undefined}>
    {#each shown as l (l)}<span role={decorative ? undefined : 'listitem'} data-label={l} title={LABEL_HELP[l as Label] ?? l}><Chip>{l}</Chip></span>{/each}
    {#if more > 0}<span role={decorative ? undefined : 'listitem'} class="t-caption more" title={all.slice(max).join(', ')}>+{more}</span>{/if}
  </span>
{/if}

<style>
  .chips { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--size-1); vertical-align: middle; }
  .chips > span { display: inline-flex; }
  .more { color: var(--fg-muted); }
</style>
