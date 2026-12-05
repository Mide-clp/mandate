<!--
  LabelChips: a find's or an asset's labels (Meme, Protocol, Project, Layer 1 ...; the operator, 12 Oct 2026: "I want
  each discovered to have labels like meme, protocol, project") as small neutral Chips, in the taxonomy's order. Each
  chip names its meaning for a screen reader and on hover. Never interactive: the filter is LabelFilter.
  Shared by platform/ui (decision D23): each console passes its own taxonomy order and help lines.
  Props: labels (string[]), order (the taxonomy order), help (label to its meaning), max (the most shown; the rest become "+2"), decorative (inside a control whose
  accessible name already says the labels, such as a watchlist card: hidden from assistive tech, no list roles).
  Hooks: [data-component="LabelChips"], [data-label=<label>].
-->
<script lang="ts">
  import Chip from './Chip.svelte';
  let { labels, max = 4, decorative = false, order = [], help = {} }: {
    labels: readonly string[] | null | undefined; max?: number; decorative?: boolean; order?: readonly string[]; help?: Record<string, string>;
  } = $props();
  const rank = (l: string) => { const i = order.indexOf(l); return i < 0 ? order.length : i; };
  const all = $derived([...new Set(labels ?? [])].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b)));
  const shown = $derived(all.slice(0, max));
  const more = $derived(all.length - shown.length);
</script>

{#if all.length}
  <span class="chips" data-component="LabelChips" role={decorative ? undefined : 'list'} aria-label={decorative ? undefined : 'Labels'} aria-hidden={decorative ? 'true' : undefined}>
    {#each shown as l (l)}<span role={decorative ? undefined : 'listitem'} data-label={l} title={help[l] ?? l}><Chip>{l}</Chip></span>{/each}
    {#if more > 0}<span role={decorative ? undefined : 'listitem'} class="t-caption more" title={all.slice(max).join(', ')}>+{more}</span>{/if}
  </span>
{/if}

<style>
  .chips { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--size-1); vertical-align: middle; }
  .chips > span { display: inline-flex; }
  .more { color: var(--fg-muted); }
</style>
