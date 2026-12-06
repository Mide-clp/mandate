<!-- The coin's price: the figure, its move over the chosen period, one line, and the market figures that are known. -->
<script lang="ts">
  import type { Market, Range } from './api';
  import { big, signed } from './words';
  import { price as money } from '$lib/format';
  import { ddt } from '$lib/desk';
  import Credit from './Credit.svelte';

  let { market, sym }: { market: Market | null; sym: string } = $props();
  const NAME: Record<Range, [string, string]> = { '24h': ['24H', '24 hours'], '7d': ['7D', '7 days'], '30d': ['30D', '30 days'], '90d': ['90D', '90 days'] };
  let range = $state<Range>('30d');
  const ranges = $derived((market?.ranges ?? []).filter((r) => (market?.series[r]?.length ?? 0) > 1));
  const rg = $derived(ranges.includes(range) ? range : (ranges[0] ?? null));
  const W = 640, H = 180;
  const plot = $derived.by(() => {
    const s = rg ? (market?.series[rg] ?? []) : [];
    if (s.length < 2) return null;
    const vs = s.map((p) => p.v), mn = Math.min(...vs), mx = Math.max(...vs);
    const pts = s.map((p, i) => `${((i * W) / (s.length - 1)).toFixed(1)},${(10 + (1 - (p.v - mn) / (mx - mn || 1)) * (H - 20)).toFixed(1)}`).join(' ');
    return { pts, mn, mx };
  });
  const move = $derived(rg ? (market?.change_pct[rg] ?? null) : null);
  // the move over every period Mandate has, and two shares worked out from the figures below
  const moves = $derived((['24h', '7d', '30d', '90d'] as Range[]).map((r) => [r, market?.change_pct[r]] as [Range, number | null | undefined]).filter((m): m is [Range, number] => m[1] != null));
  const share = (a: number | null | undefined, b: number | null | undefined) => (a && b && a <= b * 100 ? Number(((a / b) * 100).toFixed(a / b < 0.1 ? 1 : 0)) : null);
  const out = $derived(share(market?.market_cap_usd, market?.fdv_usd));
  const turn = $derived(share(market?.volume_24h_usd, market?.market_cap_usd));
  const figs = $derived(
    ([['Market cap', market?.market_cap_usd], ['Value if every coin were out', market?.fdv_usd], ['Traded in 24 hours', market?.volume_24h_usd], ['Money in its pools', market?.liquidity_usd]] as [string, number | null | undefined][]).filter((f) => f[1] != null && f[1] > 0)
  );
  // CoinGecko and GeckoTerminal are credited in their own words under the numbers; any other source is named in the heading
  const src = $derived((market?.source || 'CoinGecko').toLowerCase());
  const other = $derived((market?.source || '').split(/,| and /).map((x) => x.trim()).filter((x) => x && !/^(coingecko|geckoterminal)$/i.test(x)).join(' and '));
</script>

<section class="sec" id="price">
  <header><h2 class="h2">Price</h2>{#if market?.as_of}<span class="by">{other ? `From ${other} · ` : ''}{ddt(market.as_of)}</span>{/if}</header>
  {#if market?.price_usd != null}
    <div class="pr">
      <p class="now">{money(market.price_usd)}{#if move != null && rg}<small>{signed(move, 1)} in {NAME[rg][1]}</small>{/if}</p>
      {#if ranges.length > 1}<div class="rg" role="group" aria-label="Period">{#each ranges as r (r)}<button class="chip" aria-pressed={r === rg} onclick={() => (range = r)}>{NAME[r][0]}</button>{/each}</div>{/if}
    </div>
    {#if plot && rg}
      <div class="plot">
        <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" role="img" aria-label="{sym} price over {NAME[rg][1]}{move != null ? `: ${move >= 0 ? 'up' : 'down'} ${Math.abs(move).toFixed(1)}%` : ''}"><polyline points={plot.pts} fill="none" stroke="var(--ink)" stroke-width="1.5" vector-effect="non-scaling-stroke" /></svg>
        <div class="ax"><span>High {money(plot.mx)}</span><span>Low {money(plot.mn)}</span></div>
      </div>
    {:else}<p class="none">No price history yet.</p>{/if}
    {#if moves.length > 1}<p class="moves">{#each moves as [r, v] (r)}<span>{NAME[r][1]} <b class:up={v > 0} class:down={v < 0}>{signed(v, 1)}</b></span>{/each}</p>{/if}
    {#if out != null || turn != null}<p class="moves quiet">{#if out != null}<span>{out}% of all its coins are out</span>{/if}{#if turn != null}<span>A day's trading is {turn}% of its market cap</span>{/if}</p>{/if}
    {#if figs.length}<dl class="figs" style="--n:{figs.length}">{#each figs as [l, v] (l)}<div><dt>{l}</dt><dd>{big(v)}</dd></div>{/each}</dl>{/if}
    {#if src.includes('coingecko')}<Credit kind="price" />{/if}
    {#if src.includes('geckoterminal')}<Credit kind="onchain" />{/if}
  {:else}
    <p class="none">No price is available for {sym} right now.</p>
  {/if}
</section>

<style>
  .pr { display: flex; align-items: baseline; justify-content: space-between; gap: 16px; padding-top: 16px; flex-wrap: wrap; }
  .now { font: 600 28px var(--sans); }
  .now small { font: 400 14px var(--sans); color: var(--ink-2); margin-left: 8px; }
  .rg { display: flex; gap: 6px; }
  .rg .chip { height: 26px; padding: 0 10px; font-size: 13px; }
  .plot { margin-top: 12px; }
  .plot svg { display: block; width: 100%; height: 180px; }
  .ax { display: flex; justify-content: space-between; font-size: 12px; color: var(--ink-3); margin-top: 4px; }
  .figs { display: grid; grid-template-columns: repeat(var(--n, 4), 1fr); margin: 16px 0 0; border-top: 1px solid var(--rule); border-bottom: 1px solid var(--rule); }
  .figs > div { padding: 12px 16px 12px 0; }
  .figs > div + div { padding-left: 16px; border-left: 1px solid var(--rule); }
  .moves { display: flex; flex-wrap: wrap; gap: 6px 22px; margin: 14px 0 0; font-size: 14px; color: var(--ink-2); }
  .moves b { font-weight: 600; color: var(--ink); font-variant-numeric: tabular-nums; }
  .moves b.up { color: var(--green); }
  .moves b.down { color: var(--red, #a3342c); }
  .moves.quiet { margin-top: 6px; font-size: 13.5px; color: var(--ink-3); }
  .figs dt { font-size: 13px; color: var(--ink-3); }
  .figs dd { margin: 2px 0 0; font-weight: 600; font-size: 17px; }
  .none { padding: 14px 0; border-bottom: 1px solid var(--rule); color: var(--ink-2); }
  @media (max-width: 860px) {
    .figs { grid-template-columns: 1fr 1fr; }
    .figs > div { border-left: 0 !important; padding-left: 0 !important; }
  }
</style>
