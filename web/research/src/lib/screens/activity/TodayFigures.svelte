<!--
  TodayFigures: a ruled 2 by 2 grid of today's outcome figures (editorial signatures "Ruled grid"): micro-label over a
  mono figure over a muted sub line, hairlines between cells, no boxes. A changed figure gets the highlighter pass.
  Props: cells ({ label, value, sub }[], four).
-->
<script lang="ts">
  import { flashOnChange } from '#lib/motion/flash';
  let { cells }: { cells: { label: string; value: string | number | null; sub?: string }[] } = $props();
</script>

<dl class="ruled" data-component="TodayFigures">
  {#each cells as c (c.label)}
    <div class="cell" data-tile={c.label}>
      <dt class="t-label">{c.label}</dt>
      <dd><span class="t-tile fig" use:flashOnChange={c.value}>{c.value ?? 'not known'}</span>{#if c.sub}<span class="t-caption sub">{c.sub}</span>{/if}</dd>
    </div>
  {/each}
</dl>

<style>
  .ruled { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); margin: var(--size-3) 0 0; }
  .cell { padding: var(--size-2) var(--size-4) var(--size-3); border-left: 1px solid var(--border-subtle); min-width: 0; }
  .cell:nth-child(odd) { padding-left: 0; border-left: 0; }
  .cell:nth-child(n + 3) { border-top: 1px solid var(--border-subtle); padding-top: var(--size-3); }
  dt { color: var(--fg-muted); margin-bottom: var(--size-1); }
  dd { margin: 0; display: grid; }
  .fig { display: inline-block; justify-self: start; }
  .sub { color: var(--fg-muted); }
</style>
