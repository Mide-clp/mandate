<!--
  OnChainPanel: a token's or coin's market structure (the asset page redesign, section 6 for crypto): the figures a
  crypto reader checks first (market cap, FDV and its ratio to market cap, volume, liquidity, holders and the top 10
  holders' share), the deepest pools with their liquidity, and the screening rules' result in one line, with each
  rule behind a disclosure. Every figure comes from the market read, the finding and the identity as served.
  Then what CoinMarketCap says of it, from the profile the core reads weekly: its tags (at most 8, the project's own
  words), one link per kind (website, docs, source code, explorer) and its contracts by chain.
  Props: market (SubjectMarket | null), checks (FindChecks | null), identity (AssetIdentity | null), cmc (CmcView | null,
  optional), checksBlock (optional snippet: the full screening rules, shown in the disclosure).
  Hooks: [data-component="OnChainPanel"], [data-chain-fig={key}], [data-pool], [data-rules], [data-cmc] with
  [data-cmc-tag], [data-cmc-link={kind}], [data-cmc-contract={chain}].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { SubjectMarket, FindChecks } from '#lib/screens/detail/api';
  import type { AssetIdentity } from '#lib/components/identity';
  import type { CmcView } from './api';
  import { money } from './words';

  let { market, checks = null, identity = null, cmc = null, checksBlock }: { market: SubjectMarket | null; checks?: FindChecks | null; identity?: AssetIdentity | null; cmc?: CmcView | null; checksBlock?: Snippet } = $props();

  const prof = $derived(cmc?.profile ?? null);
  const tags = $derived((prof?.tags ?? []).filter((t) => (t.group ?? '').toUpperCase() !== 'OTHERS').slice(0, 8));
  const links = $derived((prof?.links ?? []).filter((l) => ['website', 'technical_doc', 'source_code', 'explorer'].includes(l.kind)));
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
  {#if prof && (tags.length || links.length || prof.contracts.length)}
    <div class="cmc" data-cmc>
      <p class="t-label k">From CoinMarketCap{#if cmc?.url} · <a class="u" href={cmc.url} target="_blank" rel="noopener noreferrer">its page</a>{/if}</p>
      {#if tags.length}
        <p class="t-secondary"><span class="t-caption muted-inline">Tags, the project's own words:</span> {#each tags as t, i (t.slug)}<span data-cmc-tag>{t.name ?? t.slug}</span>{i < tags.length - 1 ? ', ' : ''}{/each}</p>
      {/if}
      {#if links.length}
        <p class="t-secondary">{#each links as l, i (l.kind)}<a class="u" data-cmc-link={l.kind} href={l.url} target="_blank" rel="noopener noreferrer">{l.label}</a>{i < links.length - 1 ? ' · ' : ''}{/each}</p>
      {/if}
      {#if prof.contracts.length}
        <ul class="contracts">
          {#each prof.contracts as c (c.chain + c.address)}
            <li data-cmc-contract={c.chain}><span class="t-secondary">{c.chain}</span> <span class="t-data" title={c.address}>{short(c.address)}</span></li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
  {#if checks}
    <div class="rules" data-rules>
      <p class="t-secondary"><span class="t-label k">Screening rules</span> Must pass {checks.hard_passed} of {checks.hard} · advisory {checks.soft_passed} of {checks.soft}{checks.at ? '' : ''}.</p>
      {#if checksBlock}
        <button type="button" class="link t-secondary" aria-expanded={open} onclick={() => (open = !open)}>{open ? 'Hide each rule' : 'Show each rule, with its numbers'}</button>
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
  .cmc { display: grid; gap: var(--size-2); min-width: 0; }
  .cmc p { margin: 0; overflow-wrap: anywhere; }
  .muted-inline { color: var(--fg-muted); }
  .contracts li { grid-template-columns: auto minmax(0, 1fr); }
  .rules button { justify-self: start; min-height: var(--size-8); color: var(--fg); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
</style>
