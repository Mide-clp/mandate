<!--
  Figures: a ruled row of two to four figures under a lede (editorial signatures, ruled grid: hairlines between the
  cells, no boxes). Micro-label, then the figure in mono, then a muted line saying what it is about. A figure that
  changes from the server gets the highlighter pass. Phone: two by two.
  Props: items ({ label, value, sub }), label (accessible name of the group).
-->
<script lang="ts">
  import { flashOnChange } from '#lib/motion/flash';
  type Item = { label: string; value: string | number | null; sub?: string };
  let { items, label, cols }: { items: Item[]; label: string; cols?: number } = $props();
</script>

<dl class="figs" aria-label={label} data-component="Figures" style:--n={cols ?? items.length} class:two={cols === 2}>
  {#each items as it (it.label)}
    <div class="cell">
      <dt class="t-label lb">{it.label}</dt>
      <dd class="v"><span class="t-data fig" class:na={it.value === null} use:flashOnChange={it.value}>{it.value ?? 'n/a'}</span></dd>
      {#if it.sub}<dd class="t-secondary sub">{it.sub}</dd>{/if}
    </div>
  {/each}
</dl>

<style>
  .figs { display: grid; grid-template-columns: repeat(var(--n, 4), minmax(0, 1fr)); margin: 0; border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); }
  .cell { display: grid; align-content: start; gap: 2px; min-width: 0; padding: var(--size-3) var(--size-4); border-left: 1px solid var(--border-subtle); }
  .cell:first-child { padding-left: 0; border-left: 0; }
  .lb { margin: 0; color: var(--fg-muted); }
  .v { margin: var(--size-1) 0 0; }
  .fig { font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; }
  .na { color: var(--fg-muted); }
  .sub { margin: 0; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--fg-muted); }
  .figs.two .cell:nth-child(3) { padding-left: 0; border-left: 0; }
  .figs.two .cell:nth-child(n + 3) { border-top: 1px solid var(--border-subtle); }
  @media (width < 1024px) {
    .figs { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .cell:nth-child(3) { padding-left: 0; border-left: 0; }
    .cell:nth-child(n + 3) { border-top: 1px solid var(--border-subtle); }
  }
</style>
