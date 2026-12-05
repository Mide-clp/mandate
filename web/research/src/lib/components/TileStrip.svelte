<!--
  TileStrip: the four-tile counter strip (memo inventory "Counter tile and four-tile strip"; layout skill). Equal
  columns, 80 px tall, 24 px apart, a hairline above and below, no boxes: micro-label over a 24 px mono value over a
  13 px sub line (the Mainframe stat cell). Two by two with 8 px gaps on hand. A tile never shows 0 for an unknown:
  a missing figure is n/a; a money figure goes through CostTip; `estimated` follows the value in fg.muted. A figure
  that changes from the server gets the highlighter pass (lib/motion/flash.ts). A tile with a series draws a 24 px
  sparkline (the last 14 days) under its figure, traced once from the left.
  Props: tiles ({ label, value?, cost?, sub?, estimated? }[], four of them).
  Hooks: section[data-block="tiles"] (no heading: each label names itself), [data-tile].
-->
<script lang="ts">
  import type { CostValue } from '#lib/api';
  import CostTip from './tips/CostTip.svelte';
  import { flashOnChange } from '#lib/motion/flash';
  /** `flash: false` for a figure the operator's own actions change (the Needs you count): it swaps without a mark. */
  export type Tile = { label: string; value?: string | number | null; cost?: CostValue | null; sub?: string; estimated?: boolean; flash?: boolean; series?: number[] };
  /** ruled: the Newsprint collapsed grid (hairlines between cells, no rules above or below; the BlockHead carries the 2 px rule). */
  let { tiles, ruled = false }: { tiles: Tile[]; ruled?: boolean } = $props();
</script>

<section class="strip" class:ruled data-block="tiles" data-component="TileStrip" aria-label="Today">
  {#each tiles as t (t.label)}
    <div class="tile" data-tile={t.label}>
      <span class="t-label label">{t.label}</span>
      <span class="value">
        <span class="fig signal" use:flashOnChange={t.flash === false ? null : (t.cost ?? t.value)}>
          {#if t.cost !== undefined}<CostTip cost={t.cost} scope="UTC day today" type="t-tile" />
          {:else}<span class="t-tile" class:na={t.value === null || t.value === undefined}>{t.value ?? 'n/a'}</span>{/if}
        </span>
        {#if t.estimated}<span class="t-caption est">estimated</span>{/if}
      </span>
      {#if t.series && t.series.length > 1}
        {@const mx = Math.max(...t.series)}
        {@const mn = Math.min(...t.series)}
        {@const span = Math.max(mx - mn, mx * 0.2, 1e-9)}
        <svg class="spark" viewBox={`0 0 ${(t.series.length - 1) * 10} 24`} preserveAspectRatio="none" role="presentation" focusable="false">
          <polyline pathLength="1" points={t.series.map((v, i) => `${i * 10},${(22 - ((v - mn) / span) * 20).toFixed(1)}`).join(' ')} />
          <circle cx={(t.series.length - 1) * 10} cy={(22 - ((t.series[t.series.length - 1] - mn) / span) * 20).toFixed(1)} r="2" />
        </svg>
      {/if}
      <span class="t-secondary sub">{t.sub ?? ''}</span>
    </div>
  {/each}
</section>

<style>
  .strip { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-2); padding-block: var(--size-2); border-block: 1px solid var(--border-subtle); }
  @media (--bp-desk) { .strip { grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--size-6); height: var(--row-tile); padding-block: 0; align-items: center; } }
  .tile { display: grid; align-content: center; min-width: 0; }
  .strip.ruled { border-block: 0; padding-block: var(--size-3) 0; gap: 0; row-gap: var(--size-4); height: auto; }
  .strip.ruled .tile { padding: 2px var(--size-4) 4px; border-left: 1px solid var(--border-subtle); gap: 6px; }
  .strip.ruled .tile:first-child { padding-left: 0; border-left: 0; }
  @media (width < 1024px) { .strip.ruled .tile:nth-child(3) { padding-left: 0; border-left: 0; } }
  .label, .sub { color: var(--fg-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .value { display: flex; align-items: baseline; gap: var(--size-2); min-width: 0; }
  .na { color: var(--tile-fg-unknown); }
  .est { color: var(--fg-muted); }
  .fig { display: inline-block; }
  .spark { width: 100%; height: 24px; overflow: visible; }
  .spark polyline { fill: none; stroke: var(--fg); stroke-width: 1.25; vector-effect: non-scaling-stroke; stroke-dasharray: 1; stroke-dashoffset: 0; }
  .spark circle { fill: var(--fg); vector-effect: non-scaling-stroke; }
  @media (prefers-reduced-motion: no-preference) { .spark polyline { animation: spark-trace 700ms 200ms var(--ease-enter) both; } }
  @keyframes -global-spark-trace { from { stroke-dashoffset: 1; } }
</style>
