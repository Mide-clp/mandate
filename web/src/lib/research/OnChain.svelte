<!-- On-chain: the coin's address, who holds it, its pools, the safety checks, and where else to see it. -->
<script lang="ts">
  import type { Finding, Identity, Market } from './api';
  import { big, safeUrl } from './words';
  import { num } from '$lib/format';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Credit from './Credit.svelte';

  let { mint, identity, market, finding }: { mint: string; identity: Identity | null; market: Market | null; finding: Finding | null } = $props();
  const ck = $derived(finding?.checks ?? null);
  // Pools come with the price. GeckoTerminal's credit goes under the rows in its own words. Other sources go on the row.
  const gt = $derived(/geckoterminal/i.test(market?.source ?? ''));
  const pools = $derived(gt ? '' : market?.source ? `From ${market.source}` : '');
  const rows = $derived(
    ([['Holders', ck?.holders != null ? num(ck.holders) : '', 'From Solana'], ['Top 10 wallets hold', ck?.top10_pct != null ? `${ck.top10_pct.toFixed(1)}%` : '', 'From Solana'], ['Money in its pools', market?.liquidity_usd ? big(market.liquidity_usd) : '', pools], ['Biggest pool', market?.dex ? market.dex.charAt(0).toUpperCase() + market.dex.slice(1) : '', pools]] as [string, string, string][]).filter((x) => x[1])
  );
  // A check with no read is not listed. The page says only what is known.
  const checks = $derived((ck?.rows ?? []).filter((c) => c.state === 'pass' || c.state === 'fail'));
  const links = (l: { label: string; url: string }[] | undefined) => (l ?? []).filter((x) => safeUrl(x.url));
  let copied = $state(false);
  function copy() {
    navigator.clipboard?.writeText(mint).then(() => ((copied = true), setTimeout(() => (copied = false), 2000)), () => {});
  }
</script>

<section class="sec" id="onchain">
  <header><h2 class="h2">On-chain</h2></header>
  <dl class="vrows">
    <div><dt>Address</dt><dd><span class="mono addr">{mint}</span> <button class="lk" onclick={copy}>{copied ? 'Copied' : 'Copy'}</button></dd></div>
    {#each rows as [l, v, from] (l)}<div><dt>{l}</dt><dd><b>{v}</b>{#if from}<small class="from">{from}</small>{/if}</dd></div>{/each}
  </dl>
  {#if gt && (market?.liquidity_usd || market?.dex)}<Credit kind="onchain" />{/if}
  {#if checks.length}
    <p class="sub">Safety checks: {checks.filter((c) => c.state === 'pass').length} of {checks.length} passed</p>
    <ul class="chk">{#each checks as c (c.name)}<li><Mark st={c.state === 'pass' ? 'holds' : 'out'} word={c.state === 'pass' ? 'Passed' : 'Look at this'} /><span>{c.state === 'pass' ? c.says || c.label : c.fails || c.label}</span></li>{/each}</ul>
  {/if}
  {#if links(identity?.direct).length}<p class="links"><span class="faint">See it elsewhere</span>{#each links(identity?.direct) as l (l.url)}<a href={l.url} target="_blank" rel="noopener noreferrer">{l.label}<Icon name="out" /></a>{/each}</p>{/if}
  {#if links(identity?.project).length}<p class="links"><span class="faint">The project's own links</span>{#each links(identity?.project) as l (l.url)}<a href={l.url} target="_blank" rel="noopener noreferrer">{l.label}<Icon name="out" /></a>{/each}</p>{/if}
</section>

<style>
  .vrows { margin: 4px 0 0; }
  .vrows > div { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: 16px; padding: 12px 0; border-bottom: 1px solid var(--rule); }
  .vrows dt { color: var(--ink-2); font-size: 14px; }
  .vrows dd { margin: 0; }
  .from { margin-left: 10px; font-size: 13px; color: var(--ink-3); }
  .addr { overflow-wrap: anywhere; font-size: 13.5px; }
  .lk { background: none; border: 0; padding: 0; margin-left: 8px; font: inherit; font-size: 14px; color: var(--green); text-decoration: underline; text-underline-offset: 3px; }
  .sub { font: 600 13px var(--sans); color: var(--ink-2); padding: 18px 0 6px; }
  .chk { list-style: none; margin: 0; padding: 0; }
  .chk li { display: grid; grid-template-columns: 130px 1fr; gap: 12px; padding: 9px 0; border-bottom: 1px solid var(--rule); font-size: 15px; }
  .links { display: flex; gap: 6px 16px; flex-wrap: wrap; margin-top: 14px; font-size: 14px; }
  .links a { display: inline-flex; gap: 4px; align-items: center; }
  .links :global(.ic) { width: 12px; height: 12px; }
  @media (max-width: 860px) {
    .vrows > div { grid-template-columns: 1fr; gap: 2px; }
    .chk li { grid-template-columns: 1fr; gap: 2px; }
  }
</style>
