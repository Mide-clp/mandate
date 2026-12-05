<!--
  Counters: an AI session's running figures as a ruled strip (editorial signatures, ruled grid): steps, actions,
  claims and cost. A figure that changes while the page is open gets the highlighter pass (component-signature-motion:
  a stroke drawn under it from the left, gone by 300 ms; never on first render, never under reduced motion).
  Props: items ({ label, value, sub, cost }); cost renders through CostTip with the eight-digit tooltip.
-->
<script lang="ts">
  import { CostTip } from '#lib/components';
  import { flashOnChange } from '#lib/motion/flash';
  type Item = { label: string; value?: string | number; sub: string; cost?: string | null };
  let { items }: { items: Item[] } = $props();
</script>

<dl class="strip" data-component="Counters">
  {#each items as it (it.label)}
    <div class="cell">
      <dt class="t-label">{it.label}</dt>
      <dd class="fig">
        {#if it.cost !== undefined}
          <span use:flashOnChange={it.cost}><CostTip cost={it.cost} unpriced="Not priced" scope="this AI session" type="t-tile" /></span>
        {:else}
          <span class="t-tile" use:flashOnChange={it.value}>{it.value}</span>
        {/if}
      </dd>
      <dd class="sub t-secondary">{it.sub}</dd>
    </div>
  {/each}
</dl>

<style>
  .strip { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); margin: 0; border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); }
  .cell { display: grid; gap: var(--size-1); padding: var(--size-3) var(--size-4); border-left: 1px solid var(--border-subtle); min-width: 0; }
  .cell:first-child { border-left: 0; padding-left: 0; }
  dt { color: var(--fg-muted); }
  dd { margin: 0; }
  .fig span { display: inline-block; }
  .sub { color: var(--fg-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  @media (width < 640px) {
    .strip { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .cell:nth-child(3) { border-left: 0; padding-left: 0; }
    .cell:nth-child(n + 3) { border-top: 1px solid var(--border-subtle); }
  }
</style>
