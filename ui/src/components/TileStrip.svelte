<!--
  TileStrip: the four-tile counter strip (BoardUI stat cards; layout skill). Equal columns 16 px apart, each tile a
  filled card (card.bg, card.border, radius.card, shadow.card, 16 px padding): a 12/16 label over a 24 px figure in the
  figure role (sans, tabular by default) over a 13 px sub line. ruled (opt-in) is the editorial collapsed grid instead. Two by two with 8 px gaps on hand. A tile never shows 0 for an unknown:
  a missing figure is n/a; a money figure goes through CostTip; `estimated` follows the value in fg.muted. A figure
  that changes from the server gets the highlighter pass (lib/motion/flash.ts). A tile with a series draws a 24 px
  sparkline (the last 14 days) under its figure, traced once from the left.
  Shared by platform/ui (decision D23); adds meter and tone for a figure against its limit.
  Props: tiles ({ label, value?, cost?, sub?, estimated?, series?, meter?, tone? }[], four of them), ruled.
  Hooks: section[data-block="tiles"] (no heading: each label names itself), [data-tile].
-->
<script lang="ts" module>
  import type { CostValue } from './types';
  /** `flash: false` for a figure the operator's own actions change: it swaps without a mark. meter (0 to 1) draws a
   *  thin fill under the figure for a figure against its limit (exposure used of the cap), with the limit in sub. */
  export type Tile = { label: string; value?: string | number | null; cost?: CostValue | null; sub?: string; estimated?: boolean; flash?: boolean; series?: number[]; meter?: number | null; tone?: 'warn' | 'danger' | null };
</script>

<script lang="ts">
  import CostTip from './tips/CostTip.svelte';
  import { flashOnChange } from '../motion/flash';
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
        {@const endY = 22 - ((t.series[t.series.length - 1] - mn) / span) * 20}
        <span class="spark-box">
          <svg class="spark" viewBox={`0 0 ${(t.series.length - 1) * 10} 24`} preserveAspectRatio="none" role="presentation" focusable="false">
            <polyline pathLength="1" points={t.series.map((v, i) => `${i * 10},${(22 - ((v - mn) / span) * 20).toFixed(1)}`).join(' ')} />
          </svg>
          <!-- The end dot sits outside the stretched SVG so it stays round at any tile width. -->
          <i class="end" aria-hidden="true" style:top={`${((endY / 24) * 100).toFixed(1)}%`}></i>
        </span>
      {/if}
      {#if t.meter !== undefined && t.meter !== null}<span class="meter" data-tone={t.tone ?? undefined} aria-hidden="true"><i style:--m={Math.max(0, Math.min(1, t.meter))}></i></span>{/if}
      <span class="t-secondary sub">{t.sub ?? ''}</span>
    </div>
  {/each}
</section>

<style>
  .strip { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-2); }
  @media (width >= 1024px) { .strip { grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--size-4); } }
  .tile { display: grid; align-content: start; gap: var(--size-1); min-width: 0; padding: var(--size-4); border: 1px solid var(--card-border, var(--border-subtle)); border-radius: var(--radius-card, var(--radius-lg)); background: var(--card-bg, var(--bg-app)); box-shadow: var(--shadow-card, none); }
  .strip:not(.ruled) .value { margin-top: 2px; }
  .strip.ruled { border-block: 0; padding-block: var(--size-3) 0; gap: 0; row-gap: var(--size-4); height: auto; }
  .strip.ruled .tile { padding: 2px var(--size-4) 4px; border: 0; border-left: 1px solid var(--border-subtle); border-radius: 0; background: none; box-shadow: none; gap: 6px; }
  .strip.ruled .tile:first-child { padding-left: 0; border-left: 0; }
  @media (width < 1024px) { .strip.ruled .tile:nth-child(3) { padding-left: 0; border-left: 0; } }
  .label, .sub { color: var(--fg-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .value { display: flex; align-items: baseline; gap: var(--size-2); min-width: 0; }
  .na { color: var(--tile-fg-unknown); }
  .est { color: var(--fg-muted); }
  .fig { display: inline-block; }
  .spark { width: 100%; height: 24px; overflow: visible; }
  .spark polyline { fill: none; stroke: var(--solid); stroke-width: 1.25; vector-effect: non-scaling-stroke; }
  .spark-box { position: relative; display: block; }
  .end { position: absolute; right: 0; width: 4px; height: 4px; margin: -2px -2px 0 0; border-radius: 50%; background: var(--solid); }
  @media (prefers-reduced-motion: no-preference) { .end { animation: spark-dot 200ms 880ms var(--ease-enter) both; } }
  @keyframes -global-spark-dot { from { opacity: 0; scale: 0; } }
  /* Traced once from the left: a clip on the box, since dashes do not follow pathLength under a non-scaling stroke. */
  @media (prefers-reduced-motion: no-preference) { .spark { animation: spark-trace 700ms 200ms var(--ease-enter) both; } }
  .meter { position: relative; display: block; height: 4px; margin: 4px 0 2px; border-radius: var(--radius-pill); background: var(--bg-element); overflow: hidden; }
  .meter i { position: absolute; inset: 0; background: var(--solid); transform-origin: left; scale: var(--m) 1; }
  .meter[data-tone="warn"] i { background: var(--fg-warning); }
  .meter[data-tone="danger"] i { background: var(--fg-danger); }
  @media (prefers-reduced-motion: no-preference) { .meter i { animation: meter-fill 900ms 260ms var(--ease-studio) both; } }
  @keyframes -global-meter-fill { from { scale: 0 1; } }
  @keyframes -global-spark-trace { from { clip-path: inset(0 100% 0 0); } to { clip-path: inset(0); } }
</style>
