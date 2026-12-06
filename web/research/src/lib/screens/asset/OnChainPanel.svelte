<!--
  OnChainPanel: a token's or coin's market structure: the figures a
  crypto reader checks first (market cap, FDV and its ratio to market cap, volume, liquidity, holders and the top 10
  holders' share), the deepest pools with their liquidity, and the screening rules' result in one line, with each
  rule behind a disclosure. Every figure comes from the market read, the finding and the identity as served.
  Props: market (SubjectMarket | null), checks (FindChecks | null), identity (AssetIdentity | null), checksBlock (optional snippet: the full screening rules, shown in the disclosure).
  Hooks: [data-component="OnChainPanel"], [data-chain-fig={key}], [data-pool], [data-rules].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { SubjectMarket, FindChecks } from '#lib/screens/detail/api';
  import type { AssetIdentity } from '#lib/components/identity';
  import { money } from './words';
  import { who } from '#lib/mandate/me.svelte';

  let { market, checks = null, identity = null, checksBlock }: { market: SubjectMarket | null; checks?: FindChecks | null; identity?: AssetIdentity | null; checksBlock?: Snippet } = $props();

  const short = (a: string) => (a.length > 16 ? `${a.slice(0, 6)}...${a.slice(-4)}` : a);

  const figs = $derived.by(() => {
    const m = market;
    const ratio = m?.fdv_usd && m.market_cap_usd ? m.fdv_usd / m.market_cap_usd : null;
    return [
      { key: 'mcap', k: 'Market cap', v: m?.market_cap_usd != null ? money(m.market_cap_usd) : null },
      { key: 'fdv', k: 'FDV', v: m?.fdv_usd != null ? money(m.fdv_usd) : null, sub: ratio ? `${ratio.toFixed(2)}x market cap` : '' },
      { key: 'tvl', k: 'TVL', v: m?.tvl_usd != null ? money(m.tvl_usd) : null },
      { key: 'vol', k: 'Volume (24h)', v: m?.volume_24h_usd != null ? money(m.volume_24h_usd) : null },
      { key: 'liq', k: 'Liquidity', v: m?.liquidity_usd != null ? money(m.liquidity_usd) : null },
      { key: 'holders', k: 'Holders', v: checks?.holders != null ? checks.holders.toLocaleString('en-US') : null },
      { key: 'top10', k: 'Top 10 holders', v: checks?.top10_pct != null ? `${checks.top10_pct.toFixed(1)}%` : null },
      { key: 'fees', k: 'Fees (30d)', v: m?.fees_30d_usd != null ? money(m.fees_30d_usd) : null },
    ].filter((f) => f.v !== null);
  });
  const pools = $derived([...(identity?.pairs ?? [])].sort((a, b) => (b.liquidity_usd ?? 0) - (a.liquidity_usd ?? 0)).slice(0, 4));
  const maxLiq = $derived(Math.max(1, ...pools.map((p) => p.liquidity_usd ?? 0)));
  let open = $state(false);
</script>

<div class="oc" data-component="OnChainPanel">
  {#if figs.length}
    <dl class="tiles">
      {#each figs as f (f.key)}
        <div class="tile" data-chain-fig={f.key}><dt class="t-caption">{f.k}</dt><dd class="t-data">{f.v}{#if f.sub}<span class="t-caption sub">{f.sub}</span>{/if}</dd></div>
      {/each}
    </dl>
  {:else}
    <p class="t-secondary muted">No market structure figures for this asset yet.</p>
  {/if}
  {#if pools.length}
    <div class="pools">
      <p class="t-label k">Deepest pools</p>
      <ul>
        {#each pools as p (p.address)}
          <li data-pool>
            <span class="t-secondary nm">{p.dex ?? 'Pool'} · <span class="t-data">{p.address.slice(0, 6)}...{p.address.slice(-4)}</span></span>
            <span class="meter" aria-hidden="true"><span style:width={`${((p.liquidity_usd ?? 0) / maxLiq) * 100}%`}></span></span>
            <span class="t-data">{p.liquidity_usd != null ? money(p.liquidity_usd) : 'not known'}</span>
          </li>
        {/each}
      </ul>
    </div>
  {/if}
  {#if checks}
    <div class="rules" data-rules>
      {#if who.admin}<p class="t-secondary"><span class="t-label k">Screening rules</span> Must pass {checks.hard_passed} of {checks.hard} · advisory {checks.soft_passed} of {checks.soft}{checks.at ? '' : ''}.</p>
      {:else}<p class="t-secondary"><span class="t-label k">Safety checks</span> {checks.hard_passed + checks.soft_passed} of {checks.hard + checks.soft} passed.</p>{/if}
      {#if checksBlock}
        <button type="button" class="link t-secondary" aria-expanded={open} onclick={() => (open = !open)}>{who.admin ? (open ? 'Hide each rule' : 'Show each rule, with its numbers') : open ? 'Hide each check' : 'Show each check, with its numbers'}</button>
        {#if open}{@render checksBlock()}{/if}
      {/if}
    </div>
  {/if}
</div>

<style>
  .oc { display: grid; gap: var(--size-5); min-width: 0; }
  .muted { margin: 0; color: var(--fg-muted); }
  .tiles { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); margin: 0; border-top: 1px solid var(--border-subtle); }
  @media (width >= 640px) { .tiles { grid-template-columns: repeat(4, minmax(0, 1fr)); } }
  .tile { display: grid; gap: 2px; padding: var(--size-3) var(--size-3) var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); min-width: 0; }
  dt, .sub { color: var(--fg-muted); }
  dd { margin: 0; display: grid; }
  .pools, .rules { display: grid; gap: var(--size-2); }
  .k { margin: 0 var(--size-2) 0 0; color: var(--fg-muted); }
  ul { display: grid; gap: var(--size-2); margin: 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) auto; gap: var(--size-3); align-items: center; }
  @media (width < 640px) { li { grid-template-columns: minmax(0, 1fr) auto; } .meter { grid-column: 1 / -1; grid-row: 2; } }
  .nm { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .meter { height: 6px; background: var(--bg-element); border-radius: 3px; overflow: hidden; }
  .meter span { display: block; height: 100%; background: var(--fg); }
  .rules p { margin: 0; }
  .rules button { justify-self: start; min-height: var(--size-8); color: var(--fg); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
</style>
