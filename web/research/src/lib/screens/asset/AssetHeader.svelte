<!--
  AssetHeader: the top of the research note (the asset page redesign). Left: the page header (crumbs "Assets / PUMP",
  the medallion mark, the name and the identity line), the core's one-line verdict that settles the position thesis,
  the research thesis and the latest report, and the price large with its move. Right on desk, under on a phone: the
  rating box. The verdict and the price take the highlighter when they changed since your last visit.
  Also owns the page-wide [data-new] styles (the highlighter's mark and its margin dot), since the header is on every
  state of the page.
  Props: head (snippet: PageHeader), verdict (string), verdictNew, price (text | null), priceValue, move (text),
  moveDir, moveWord ("over 7 days"), box (snippet: RatingBox), ids ({ price }: the morph's source id).
  Hooks: [data-component="AssetHeader"], [data-verdict], [data-head-price].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import RollingFigure from './RollingFigure.svelte';
  import { sweep } from './changed';

  let { head, verdict, verdictNew = false, price = null, priceValue = null, move = '', moveDir = 'flat', moveWord = '', box, ids = { price: 'asset-price' } }: {
    head: Snippet; verdict: string; verdictNew?: boolean; price?: string | null; priceValue?: number | null; move?: string; moveDir?: string; moveWord?: string;
    box?: Snippet; ids?: { price: string };
  } = $props();
</script>

<div class="ah" id="asset-head" data-component="AssetHeader">
  <div class="lead">
    {@render head()}
    {#if verdict}<p class="t-body verdict" data-verdict data-new={verdictNew ? 'true' : undefined} {@attach sweep(verdictNew)}>{verdict}</p>{/if}
    {#if price}
      <p class="figure" data-head-price>
        <span id={ids.price} class="big"><RollingFigure text={price} value={priceValue} class="t-tile" /></span>
        {#if move}<span class="t-data move" data-dir={moveDir}>{moveDir === 'up' ? '▲' : moveDir === 'down' ? '▼' : ''} {move}<span class="t-caption over"> {moveWord}</span></span>{/if}
      </p>
    {/if}
  </div>
  {#if box}<div class="box">{@render box()}</div>{/if}
</div>

<style>
  .ah { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-5); min-width: 0; }
  @media (width >= 1024px) { .ah { grid-template-columns: minmax(0, 1fr) minmax(18rem, 22rem); gap: var(--size-10); align-items: start; } }
  .lead { display: grid; gap: var(--size-3); min-width: 0; align-content: start; }
  .verdict { margin: 0; max-width: 62ch; font-size: var(--text-h2); line-height: var(--text-h2-lh); text-wrap: pretty; }
  .figure { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-2) var(--size-4); margin: 0; }
  .big { display: inline-flex; transform-origin: left center; font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); }
  .big :global(.roll) { font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); }
  .move { display: inline-flex; align-items: baseline; gap: var(--size-1); }
  .move[data-dir="up"] { color: var(--fg-success); }
  .move[data-dir="down"] { color: var(--fg-danger); }
  .over { color: var(--fg-muted); }
  .box { min-width: 0; }

  /* The highlighter (changed.ts): the mark sits under the text as ::before, the dot in the margin as ::after. */
  :global([data-new="true"]) { position: relative; isolation: isolate; }
  :global([data-new="true"])::before { content: ""; position: absolute; inset: -1px -3px; z-index: -1; background: var(--color-mark); transform-origin: left; opacity: 0; pointer-events: none; }
  :global([data-new="true"])::after { content: ""; position: absolute; left: -12px; top: 0.6em; width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--color-mark); box-shadow: 0 0 0 1px var(--fg-muted); pointer-events: none; }
</style>
