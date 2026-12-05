<!--
  LabelFilter: filter a list by label (Find new, Safety check, Scouting, Sign-off). One toggle per label present in the
  list with its count, in the taxonomy's order, then No label when some items have none; All clears it. One label at a
  time: pressing the chosen one again clears it too. Each toggle is a neutral sm Button with selected (aria-pressed and
  the check glyph, buttons skill). Renders nothing when no item has a label, so a list without labels stays quiet.
  Props: counts (LabelCount[] from countLabels), total (items in the list), value (bindable: a label, 'none' or null),
  label (what the group of toggles filters, for its accessible name).
  Hooks: [data-component="LabelFilter"], [data-filter=<label|all|none>].
-->
<script lang="ts">
  import Button from './Button.svelte';
  import { NO_LABEL, LABEL_HELP, type Label, type LabelCount } from '#lib/labels';
  let { counts, total, value = $bindable(null), label = 'Filter by label' }: {
    counts: LabelCount[]; total: number; value?: string | null; label?: string;
  } = $props();
  const named = $derived(counts.filter((c) => c.label !== NO_LABEL));
  const pick = (v: string | null) => (value = value === v ? null : v);
</script>

{#if named.length}
  <div class="filter" data-component="LabelFilter" role="group" aria-label={label}>
    <span class="t-label k" aria-hidden="true">Labels</span>
    <Button size="sm" variant="neutral" selected={value === null} data-filter="all" onclick={() => (value = null)}>All <span class="n">{total}</span></Button>
    {#each counts as c (c.label)}
      <Button size="sm" variant="neutral" selected={value === c.label} data-filter={c.label}
        title={c.label === NO_LABEL ? 'Items with no label yet' : LABEL_HELP[c.label as Label]} onclick={() => pick(c.label)}>
        {c.label === NO_LABEL ? 'No label' : c.label} <span class="n">{c.n}</span>
      </Button>
    {/each}
  </div>
{/if}

<style>
  .filter { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .k { margin-right: var(--size-1); color: var(--fg-muted); }
  .n { font-family: var(--font-mono); font-variant-numeric: tabular-nums; color: var(--fg-muted); }
</style>
