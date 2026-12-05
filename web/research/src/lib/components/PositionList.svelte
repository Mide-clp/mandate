<!--
  PositionList: the open positions on Home's side column (next-level Home, operator decision 11 Oct 2026). One ruled
  row per position: ticker, current value, change since bought as a signed percent in the up or down word colour with
  its arrow glyph (colour is never the only signal). A changed value gets the highlighter pass. Empty: a text line naming how positions get here.
  Props: positions (Holding[]), status (the query's), limit (rows shown before "Show all n").
-->
<script lang="ts">
  import type { Holding } from '#lib/api';
  import Glyph from './Glyph.svelte';
  import Skeleton from './Skeleton.svelte';
  import { flashOnChange } from '#lib/motion/flash';
  let { positions, status, limit = 6 }: { positions: Holding[]; status: 'pending' | 'error' | 'success'; limit?: number } = $props();
  let all = $state(false);
  const shown = $derived(all ? positions : positions.slice(0, limit));
  const usd = (v: number | null) => (v === null ? 'n/a' : v >= 1000 ? `$${Math.round(v).toLocaleString('en-US')}` : `$${v.toFixed(2)}`);
  const pct = (v: number | null) => (v === null ? 'n/a' : `${v >= 0 ? '+' : '-'}${Math.abs(v).toFixed(1)}%`);
</script>

{#if status === 'pending'}
  <Skeleton lines={4} />
{:else if !positions.length}
  <p class="t-secondary empty">No open positions. An asset you mark ready to buy opens one here.</p>
{:else}
  <ul class="pos" data-component="PositionList">
    {#each shown as p (p.subject_id)}
      {@const up = (p.pnl_percent ?? 0) >= 0}
      <li class="fx-row">
        <span class="tk">{p.ticker}</span>
        <span class="t-data val signal" use:flashOnChange={p.value}>{usd(p.value)}</span>
        <span class="t-data chg" class:up class:down={!up}>
          {#if p.pnl_percent !== null}<Glyph name={up ? 'arrow-up-right' : 'arrow-down-right'} label={up ? 'up' : 'down'} />{/if}{pct(p.pnl_percent)}
        </span>
      </li>
    {/each}
  </ul>
  {#if positions.length > limit}
    <button type="button" class="t-secondary more link" aria-expanded={all} onclick={() => (all = !all)}>{all ? 'Show fewer' : `Show all ${positions.length}`}</button>
  {/if}
{/if}

<style>
  .pos { margin: 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 1fr) auto 76px; column-gap: var(--size-4); align-items: baseline; padding: 10px 0; border-bottom: 1px solid var(--border-subtle); }
  .tk { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .val { color: var(--fg); }
  .chg { display: inline-flex; justify-content: flex-end; align-items: baseline; gap: 2px; }
  /* The arrow centres on the figure; the figure, not the glyph, gives the cell its baseline (system v2 alignment). */
  .chg :global(.glyph) { align-self: center; }
  .up { color: var(--fg-success); } .down { color: var(--fg-danger); }
  .empty { margin: 10px 0 0; color: var(--fg-muted); }
  .more { margin-top: var(--size-2); background: none; border: 0; padding: 0; color: var(--fg-muted); text-decoration: underline; text-underline-offset: 2px; cursor: pointer; }
</style>
