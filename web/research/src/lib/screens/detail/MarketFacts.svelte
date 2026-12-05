<!--
  MarketFacts: the figures beside the asset's chart, one row each (label left, the figure right in mono, aligned on
  the right edge so digits stack; a short qualifier under the figure). Built by factsFor in ./market.ts in the order
  the kind is read (size, trading, the move, holders). A figure no source gave is not a row: the line under the list
  names what is not known, once. A move carries its sign, an arrow and its colour, never colour alone.
  Rows ink in one after another on first paint (asset-rise, 40 ms apart) and are static after; reduced motion shows
  them at once.
  Props: rows (Fact[]), missing (labels not known), pending (skeleton rows).
  Hooks: [data-component="MarketFacts"], [data-fact={key}].
-->
<script lang="ts">
  import Skeleton from '#lib/components/Skeleton.svelte';
  import type { Fact } from './market';
  let { rows, missing = [], pending = false }: { rows: Fact[]; missing?: string[]; pending?: boolean } = $props();
</script>

<div class="facts" data-component="MarketFacts">
  {#if pending}
    <Skeleton lines={6} />
  {:else if rows.length}
    <dl>
      {#each rows as r, i (r.key)}
        <div class="row" data-fact={r.key} style:--i={i}>
          <dt class="t-secondary">{r.label}</dt>
          <dd>
            <span class="t-data fig" data-dir={r.dir}>{#if r.dir === 'up'}<span aria-hidden="true">▲ </span>{:else if r.dir === 'down'}<span aria-hidden="true">▼ </span>{/if}{r.value}</span>
            {#if r.sub}<span class="t-caption sub">{r.sub}</span>{/if}
          </dd>
        </div>
      {/each}
    </dl>
  {:else}
    <p class="t-secondary muted">No source gave a figure for it yet.</p>
  {/if}
  {#if !pending && missing.length}<p class="t-caption muted" data-missing>Not known yet: {missing.join(', ')}.</p>{/if}
</div>

<style>
  .facts { display: grid; gap: var(--size-3); align-content: start; min-width: 0; }
  dl { display: grid; margin: 0; }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-3); align-items: baseline; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .row:first-child { padding-top: 0; }
  dt { color: var(--fg-muted); margin: 0; }
  dd { margin: 0; display: grid; justify-items: end; text-align: right; }
  .fig { font-size: var(--text-body); line-height: var(--text-body-lh); color: var(--fg); }
  .fig[data-dir="up"] { color: var(--fg-success); }
  .fig[data-dir="down"] { color: var(--fg-danger); }
  .sub { color: var(--fg-muted); white-space: normal; }
  .muted { color: var(--fg-muted); margin: 0; }
  @media (prefers-reduced-motion: no-preference) {
    .row { animation: asset-rise 480ms var(--ease-studio) both; animation-delay: calc(var(--i, 0) * 40ms); }
  }
  @keyframes -global-asset-rise { from { opacity: 0; translate: 0 6px; } to { opacity: 1; translate: 0 0; } }
</style>
