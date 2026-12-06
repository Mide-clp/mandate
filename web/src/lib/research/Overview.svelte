<!-- Overview: what the coin is, what kind of coin, and its headline numbers, each with its source. A set of numbers
     from CoinGecko is credited in CoinGecko's own words; numbers from elsewhere say where they are from. -->
<script lang="ts">
  import type { Overview, Part } from './read';
  import { creditOf, otherSources } from './read';
  import { safeUrl } from './words';
  import { ddt } from '$lib/desk';
  import Credit from './Credit.svelte';

  let { overview, part, sym }: { overview: Overview; part: Part | null; sym: string } = $props();
  // the price has its own section; the place among all coins is said under the market cap
  const market = $derived(overview.figures.filter((f) => creditOf(f.source) && f.display && f.key !== 'price' && f.key !== 'rank'));
  const other = $derived(overview.figures.filter((f) => !creditOf(f.source) && f.display));
  const at = $derived(overview.figures.map((f) => f.at).filter(Boolean).sort().at(-1) ?? null);
  const src = $derived(overview.profile.source);
</script>

<section class="sec" id="overview">
  <header><h2 class="h2">Overview</h2>{#if at}<span class="by">Read {ddt(at)}</span>{/if}</header>
  {#if part && part.state !== 'ready' && part.line}<p class="wait" role="status">{part.line}</p>{/if}
  {#if overview.kind || overview.categories.length}
    <p class="kinds">{#if overview.kind}<span class="tag kind">{overview.kind}</span>{/if}{#each overview.categories.slice(0, 6) as c (c)}<span class="tag">{c}</span>{/each}</p>
  {/if}
  {#if overview.profile.text}
    <p class="profile">{overview.profile.text}</p>
    {#if src}<p class="from">From {#if safeUrl(src.url)}<a href={safeUrl(src.url)} target="_blank" rel="noopener noreferrer">{src.name}</a>{:else}{src.name}{/if}</p>{/if}
  {/if}
  {#if market.length}
    <dl class="tiles">{#each market as f (f.key)}<div><dt>{f.label}</dt><dd>{f.display}</dd>{#if f.sub}<p>{f.sub.charAt(0).toUpperCase() + f.sub.slice(1)}</p>{/if}</div>{/each}</dl>
    {#if market.some((f) => creditOf(f.source) === 'market')}<Credit kind="market" />{/if}
    {#if market.some((f) => creditOf(f.source) === 'onchain')}<Credit kind="onchain" />{/if}
  {/if}
  {#if other.length}
    <h3 class="sub">What {sym} earns and holds</h3>
    <dl class="tiles">{#each other as f (f.key)}<div><dt>{f.label}</dt><dd>{f.display}</dd>{#if f.sub}<p>{f.sub.charAt(0).toUpperCase() + f.sub.slice(1)}</p>{/if}</div>{/each}</dl>
    <p class="from">From {otherSources(other).join(' and ')}</p>
  {/if}
  {#if overview.line}<p class="note">{overview.line}</p>{/if}
</section>

<style>
  .kinds { display: flex; flex-wrap: wrap; gap: 6px; margin: 14px 0 0; }
  .tag { display: inline-flex; align-items: center; height: 24px; padding: 0 9px; border: 1px solid var(--rule-2); border-radius: 4px; font-size: 12.5px; color: var(--ink-2); }
  .tag.kind { border-color: var(--ink); color: var(--ink); font-weight: 600; }
  .profile { font: 400 17px/1.55 var(--serif); margin: 14px 0 0; max-width: 70ch; }
  .from { font-size: 13px; color: var(--ink-3); margin: 8px 0 0; }
  .from a { color: var(--ink-2); text-decoration: underline; text-underline-offset: 3px; }
  .tiles { display: grid; grid-template-columns: repeat(3, 1fr); margin: 18px 0 0; border-top: 1px solid var(--ink); }
  .tiles > div { padding: 14px 18px 14px 0; border-bottom: 1px solid var(--rule); }
  .tiles > div:not(:nth-child(3n + 1)) { padding-left: 18px; border-left: 1px solid var(--rule); }
  .tiles dt { font-size: 13px; color: var(--ink-3); }
  .tiles dd { margin: 3px 0 0; font-weight: 600; font-size: 20px; font-variant-numeric: tabular-nums; }
  .tiles p { margin: 3px 0 0; font-size: 13.5px; color: var(--ink-2); line-height: 1.4; }
  .sub { font: 600 13px var(--sans); color: var(--ink-2); margin: 24px 0 0; }
  .sub + .tiles { margin-top: 8px; }
  @media (max-width: 860px) {
    .tiles { grid-template-columns: 1fr 1fr; }
    .tiles > div:not(:nth-child(3n + 1)) { padding-left: 0; border-left: 0; }
    .tiles > div:nth-child(even) { padding-left: 14px; border-left: 1px solid var(--rule); }
    .tiles dd { font-size: 18px; }
  }
</style>
