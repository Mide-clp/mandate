<!--
  ThemePeers: the two groups beside a crypto theme's coins. "Similar size" answers the operator's "in the same range":
  the theme's coins and candidates valued within 0.2x to 5x of a seed's market cap, each with its multiple of the seed;
  when none is, the core's sentence names the nearest three. "Moves with" lists tracked coins whose daily moves against
  BTC follow a seed's over 30 and 90 days: candidates, not members, until you add one (or a category holds it).
  Every sentence comes from the core; this formats figures only.
  Props: similar, moves (the moves-with list), pending (the coin being added), onadd(coin) returning a promise, readonly.
  Hooks: [data-component="ThemePeers"], [data-group="similar"|"moves-with"], [data-similar=<id>], [data-nearest=<id>],
  [data-moves=<id>], [data-add-peer=<id>], [data-form-error].
-->
<script lang="ts">
  import Button from '../Button.svelte';
  import { compactUsd } from '#lib/table/types';
  import { pct, type Similar, type MovesWith } from '#lib/screens/themes/api';
  let { similar, moves, pending = null, onadd, readonly = false }: {
    similar: Similar; moves: MovesWith[]; pending?: string | null; onadd?: (coin: string) => Promise<unknown>; readonly?: boolean;
  } = $props();
  const x = (r: number) => `${r < 1 ? r.toFixed(2) : r.toFixed(1)}x`;
  const fig = (v: number | null) => (v === null ? 'n/a' : v.toFixed(2));
  let error = $state<string | null>(null);
  async function add(coin: string) {
    error = null;
    try { await onadd?.(coin); } catch (e) { error = (e as Error).message; }
  }
</script>

<div class="tp" data-component="ThemePeers">
  <section class="g" data-group="similar" aria-label="Similar size">
    <h3 class="t-label h">Similar size</h3>
    <p class="t-secondary line">{similar.line}</p>
    {#if similar.coins.length}
      <ul class="chips">
        {#each similar.coins as c (c.coingecko_id)}
          <li data-similar={c.coingecko_id}><span class="t-data sy">{c.symbol}</span><span class="t-caption muted">{compactUsd(c.market_cap)} · {x(c.ratio)}</span></li>
        {/each}
      </ul>
    {:else if similar.nearest.length}
      <ul class="chips near">
        {#each similar.nearest as c (c.coingecko_id)}
          <li data-nearest={c.coingecko_id}><span class="t-data sy">{c.symbol}</span><span class="t-caption muted">{compactUsd(c.market_cap)} · {x(c.ratio)}</span></li>
        {/each}
      </ul>
    {/if}
  </section>

  <section class="g" data-group="moves-with" aria-label="Moves with it">
    <h3 class="t-label h">Moves with it</h3>
    {#if moves.length}
      <p class="t-caption muted line">Tracked coins whose daily moves against BTC follow a seed's. Not members until you add one.</p>
      <ul class="moves">
        {#each moves as m (m.coingecko_id)}
          <li data-moves={m.coingecko_id}>
            <span class="who">
              {#if m.href}<a class="u t-data" href={m.href}>{m.symbol}</a>{:else}<span class="t-data">{m.symbol}</span>{/if}
              <span class="t-caption muted">{m.name}</span>
            </span>
            <span class="t-caption muted nums">with {m.with_symbol || m.with} · {fig(m.corr_30d)} over 30 days{m.corr_90d !== null ? `, ${fig(m.corr_90d)} over 90` : ''}{m.market_cap ? ` · ${compactUsd(m.market_cap)}` : ''}{m.rel_btc_30d !== null ? ` · ${pct(m.rel_btc_30d)} vs BTC` : ''}</span>
            {#if !readonly && onadd}
              <Button variant="ghost" size="sm" glyph="plus" pending={pending === m.coingecko_id} pendingLabel="Adding..." data-add-peer={m.coingecko_id}
                aria-label={`Add ${m.symbol} to the theme`} onclick={() => void add(m.coingecko_id)}>Add</Button>
            {/if}
          </li>
        {/each}
      </ul>
    {:else}
      <p class="t-secondary muted line">No tracked coin moves with the seeds against BTC (30 day correlation 0.5 or more).</p>
    {/if}
  </section>
  {#if error}<p class="t-secondary err" role="alert" data-form-error>{error}</p>{/if}
</div>

<style>
  .tp { display: grid; gap: var(--size-5); margin-top: var(--size-4); }
  .g { display: grid; gap: var(--size-2); }
  .h { margin: 0; color: var(--fg-muted); }
  .line { margin: 0; max-width: 72ch; }
  .muted { color: var(--fg-muted); }
  .chips { margin: 0; padding: 0; list-style: none; display: flex; flex-wrap: wrap; gap: var(--size-2) var(--size-4); }
  .chips li { display: grid; gap: 0; padding-left: var(--size-2); border-left: 2px solid var(--fg); }
  .chips.near li { border-left-color: var(--border-strong); }
  .sy { font-weight: 500; }
  .moves { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-2); }
  .moves li { display: grid; grid-template-columns: minmax(0, 10rem) minmax(0, 1fr) auto; align-items: baseline; gap: var(--size-3); padding: var(--size-1) 0; border-bottom: 1px solid var(--border-subtle); }
  .who { display: grid; }
  @media (width < 640px) { .moves li { grid-template-columns: minmax(0, 1fr) auto; } .nums { grid-column: 1 / -1; grid-row: 2; } }
  .err { margin: 0; color: var(--fg-danger-strong); }
</style>
