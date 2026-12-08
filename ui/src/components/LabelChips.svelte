<!--
  LabelChips: the labels of a find or an asset (Meme, Protocol, Project, Layer 1 ...) as small neutral Chips.
  The chips are in the taxonomy order. Each chip gives its meaning to screen readers and on hover.
  The chips are not interactive. LabelFilter is the filter.
  Each app gives its own taxonomy order and help lines.
  Props: labels (string[]), order (the taxonomy order), help (label to its meaning), max (the most chips shown; the
  others become "+2"), decorative (for use inside a control whose accessible name already gives the labels, such as a
  watchlist card: hidden from assistive tech, with no list roles).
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
