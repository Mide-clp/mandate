<!--
  AssetHero: the top of the asset page, answering what it is and what it is worth (the asset page rebuild). Order, after CoinGecko, Messari and Koyfin: the labels and the one or two sentence
  description (the asset's own words from its source, else the Scout's line, said as such); then, 8 to 4, the price
  (or money locked for a protocol) large with its move over the chosen range, the range tabs (24H, 7D, 30D, 90D,
  where the data reaches), the line, and the source and time under it; beside it the figures (MarketFacts).
  The market read is its own request: the hero reserves the chart's height and shows a skeleton until it lands, an
  inline line with Retry when it fails, and the reason when no source fits the asset; nothing above it waits.
  Hovering the line moves the big figure to that point (the chart's cursor), and leaving returns it to the latest.
  Props: market (null while loading), pending, error (a sentence), onretry, finding, kind (the subject's kind),
  fallbackLine (the Scout's one line when no description), labels (the mandate labels as LabelChips, plus a stock's
  sector; none, no chips), nav (a snippet at the top right: the stepper).
  The asset page's Position and price section reuses the chart alone: `figure={false}` drops the big
  figure (the note's header has it), `facts={false}` the figures column (the Overview has them), `notes={false}` the
  sources' raw notes (they move to the Data gaps disclosure), and `rules`, `marks` and `hot` pass to PriceChart.
  Hooks: [data-component="AssetHero"], [data-hero-price], [data-hero-move], [data-range={key}], [data-hero-source], [data-hero-labels],
  [data-hero-categories] (a coin's CoinGecko categories, under the figures).
-->
<script lang="ts">
  import { who } from '#lib/mandate/me.svelte';
  import type { Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import PriceChart from '#lib/components/charts/PriceChart.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import Button from '#lib/components/Button.svelte';
  import LabelChips from '#lib/components/LabelChips.svelte';
  import MarketFacts from './MarketFacts.svelte';
  import type { SubjectMarket, SubjectFinding, MarketRange } from './api';
  import { sourceCategories, ALL_RANGES, RANGE_SHORT, RANGE_WORD, defaultRange, primaryWord, factsFor, lineChange, dirOf, sourceLine, spanWords, tickText, readoutTime, usd, priceText } from './market';
  import { pct } from '#lib/screens/watchlist/words';

  type Rule = { v: number; label: string; tone?: 'danger' | 'muted' };
  type Mark = { key: string; t: number; letter: string; label: string; tone?: 'danger' | 'ok' | 'ink' };
  let { market, pending = false, error, onretry, finding, fallbackLine = '', labels = [], nav, figure = true, facts: showFacts = true, notes = true, rules = [], marks = [], hot = $bindable(null) }: {
    market: SubjectMarket | null; pending?: boolean; error?: string; onretry?: () => void; finding: SubjectFinding | null;
    fallbackLine?: string; labels?: string[]; nav?: Snippet; figure?: boolean; facts?: boolean; notes?: boolean; rules?: Rule[]; marks?: Mark[]; hot?: string | null;
  } = $props();

  const desk = new MediaQuery('(width >= 1024px)', true);
  let chosen = $state<MarketRange | null>(null);
  const range = $derived<MarketRange | null>(chosen && market?.ranges.includes(chosen) ? chosen : defaultRange(market));
  const pts = $derived(range ? market?.series[range] ?? [] : []);
  let cursor = $state<number | null>(null);
  const shown = $derived(cursor !== null && pts[cursor] ? pts[cursor].v : market?.primary === 'tvl' ? market?.tvl_usd ?? pts.at(-1)?.v ?? null : market?.price_usd ?? pts.at(-1)?.v ?? null);
  const moved = $derived.by(() => {
    if (!market || !range) return null;
    if (cursor !== null) return pts[cursor] && pts[0]?.v ? (pts[cursor].v / pts[0].v - 1) * 100 : null;
    return market.change_pct[range] ?? lineChange(pts);
  });
  const facts = $derived(factsFor(market, finding));
  const cats = $derived(sourceCategories(market));
  const fmt = $derived(market?.primary === 'tvl' ? usd : priceText);
  const description = $derived(market?.description || '');
  const covered = $derived(range && market ? market.covered[range] !== false : true);
  const second = $derived(market?.secondary && range && market.secondary[range]?.length ? { points: market.secondary[range]!, label: market.secondary_label ?? 'Second line', fmt: usd } : null);

  function pick(r: MarketRange) { if (market?.ranges.includes(r)) { chosen = r; cursor = null; } }
  function rangeKey(e: KeyboardEvent) {
    const offered = ALL_RANGES.filter((r) => market?.ranges.includes(r));
    const i = offered.indexOf(range as MarketRange);
    const to = e.key === 'ArrowRight' ? (i + 1) % offered.length : e.key === 'ArrowLeft' ? (i - 1 + offered.length) % offered.length : e.key === 'Home' ? 0 : e.key === 'End' ? offered.length - 1 : -1;
    if (to < 0 || !offered.length) return;
    e.preventDefault();
    chosen = offered[to];
    cursor = null;
    document.getElementById(`asset-range-${offered[to]}`)?.focus();
  }
  const height = $derived(desk.current ? 232 : 168);
</script>

<section class="hero" data-component="AssetHero" aria-label="What it is and what it is worth">
  {#if labels.length || description || fallbackLine || nav}
    <div class="top">
      <div class="about">
        {#if labels.length}
          <div class="labels" data-hero-labels><LabelChips {labels} max={6} /></div>
        {/if}
        {#if description}<p class="t-body desc" data-hero-desc>{description}</p>
        {:else if fallbackLine}<p class="t-body desc" data-hero-desc><span class="muted">From the initial screen:</span> {fallbackLine}</p>
        {:else if pending}<p class="t-body desc muted">Reading its description...</p>{/if}
      </div>
      {#if nav}<div class="nav">{@render nav()}</div>{/if}
    </div>
  {/if}

  <div class="grid" class:solo={!showFacts}>
    <div class="price-col">
      {#if market && (market.ranges.length || shown !== null)}
        <div class="head" hidden={!figure}>
          <p class="t-label k">{primaryWord(market)}</p>
          <p class="figure">
            <span class="t-tile big" data-hero-price>{shown === null ? 'not known' : fmt(shown)}</span>
            {#if moved !== null && range}
              <span class="t-data move" data-hero-move data-dir={dirOf(moved)}>
                <span aria-hidden="true">{dirOf(moved) === 'up' ? '▲' : dirOf(moved) === 'down' ? '▼' : ''}</span>
                {pct(moved)}
                <span class="t-caption over">{cursor !== null ? 'from the range start' : covered ? `over ${RANGE_WORD[range]}` : spanWords(pts)}</span>
              </span>
            {/if}
          </p>
        </div>
        {#if market.ranges.length}
          <div class="tabs" role="tablist" aria-label="Chart range" tabindex="-1">
            {#each ALL_RANGES as r (r)}
              {@const has = market.ranges.includes(r)}
              <button type="button" role="tab" id={`asset-range-${r}`} class="tab" data-range={r} aria-selected={range === r} aria-controls="asset-chart"
                aria-disabled={has ? undefined : 'true'} tabindex={range === r ? 0 : -1} title={has ? `${RANGE_WORD[r]}${market.covered[r] === false ? `, ${spanWords(market.series[r])}` : ''}` : 'No data reaches this far back'}
                onclick={() => pick(r)} onkeydown={rangeKey}>{RANGE_SHORT[r]}</button>
            {/each}
          </div>
          <div id="asset-chart" role="tabpanel" aria-labelledby={range ? `asset-range-${range}` : undefined}>
            <PriceChart points={pts} label={`${primaryWord(market)} over ${range ? RANGE_WORD[range] : 'the range'}`} {fmt} tick={(t) => tickText(t, range ?? '30d')}
              readout={(t) => readoutTime(t, range ?? '30d')} {height} drawKey={range ?? ''} bind:cursor {second} {rules} {marks} bind:hot />
          </div>
        {:else}
          <p class="t-secondary muted noline">{who.admin ? 'No price history yet; the line starts with the next marks.' : 'No price history yet.'}</p>
        {/if}
        <p class="t-caption src" data-hero-source>
          {sourceLine(market)}{market.cached && who.admin ? ' · cached' : ''}
          {#if market.source_url}<span aria-hidden="true">&nbsp;·&nbsp;</span><a class="link" href={market.source_url} target="_blank" rel="noopener noreferrer">Open on {market.source.split(/, | and /)[0]}<span class="sr-only"> (opens in new tab)</span></a>{/if}
        </p>
        {#if notes && market.notes.length && who.admin}<p class="t-caption muted notes" data-hero-notes>{market.notes.join(' ')}</p>{/if}
      {:else if pending}
        <div class="reserve" style:min-height={`${height + 120}px`} aria-busy="true"><Skeleton lines={1} height={`${height + 96}px`} /></div>
      {:else if error}
        <div class="reserve fail" style:min-height={`${height}px`}>
          <p class="t-secondary">{error}</p>
          {#if onretry}<Button size="sm" variant="neutral" glyph="rotate-cw" onclick={onretry}>Retry</Button>{/if}
        </div>
      {:else if market}
        <div class="reserve fail">
          <p class="t-secondary">{who.admin ? market.notes[0] ?? 'No market source fits this asset yet.' : 'No price is available for this coin right now.'}</p>
          {#if market.notes.length > 1 && who.admin}<p class="t-caption muted">{market.notes.slice(1).join(' ')}</p>{/if}
        </div>
      {/if}
    </div>
    {#if showFacts}<aside class="facts-col" aria-label="Key figures">
      <p class="t-label k">{market?.family === 'protocol' ? 'The protocol' : market?.family === 'stock' ? 'The stock' : 'The market'}</p>
      <MarketFacts rows={facts.rows} missing={facts.missing} pending={pending && !market} />
      {#if cats}<p class="t-caption muted" data-hero-categories><span class="cats-k">{cats.label}:</span> {cats.text}</p>{/if}
      {#if market?.pair}<p class="t-caption muted">Figures from the deepest pool, <span class="t-data">{market.pair.slice(0, 6)}...{market.pair.slice(-4)}</span>.</p>{/if}
    </aside>{/if}
  </div>
</section>

<style>
  .hero { display: grid; gap: var(--size-5); min-width: 0; }
  .top { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: flex-start; gap: var(--size-3) var(--size-8); }
  .about { display: grid; gap: var(--size-2); max-width: 72ch; min-width: 0; flex: 1 1 420px; }
  .nav { flex: none; }
  .labels { display: flex; min-width: 0; }
  .cats-k { color: var(--fg); }
  .desc { margin: 0; text-wrap: pretty; }
  .muted { color: var(--fg-muted); }
  .grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-6); }
  @media (width >= 1024px) { .grid { grid-template-columns: minmax(0, 8fr) minmax(0, 4fr); gap: 0 var(--size-12); } .grid.solo { grid-template-columns: minmax(0, 1fr); } }
  .solo .price-col { border-top: 0; padding-top: 0; }
  .price-col, .facts-col { display: grid; gap: var(--size-3); align-content: start; min-width: 0; padding-top: var(--size-3); border-top: 2px solid var(--fg); }
  .k { margin: 0; }
  .head { display: grid; gap: var(--size-1); }
  .figure { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-2) var(--size-4); margin: 0; }
  .big { font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); }
  .move { display: inline-flex; align-items: baseline; gap: var(--size-1); font-size: var(--text-body); line-height: var(--text-body-lh); }
  .move[data-dir="up"] { color: var(--fg-success); }
  .move[data-dir="down"] { color: var(--fg-danger); }
  .move[data-dir="flat"] { color: var(--fg-muted); }
  .over { color: var(--fg-muted); margin-left: var(--size-1); }
  .tabs { display: flex; gap: var(--size-5); border-bottom: 1px solid var(--border-subtle); }
  .tab { position: relative; height: var(--size-8); padding: 0; border: 0; background: none; color: var(--fg-muted); font: inherit; font-family: var(--font-mono); font-size: var(--text-label); letter-spacing: var(--tracking-label); cursor: pointer; }
  .tab[aria-selected="true"] { color: var(--fg); }
  .tab[aria-selected="true"]::after { content: ""; position: absolute; left: 0; right: 0; bottom: -1px; height: 2px; background: var(--fg); }
  .tab[aria-disabled="true"] { color: var(--fg-muted); opacity: 0.5; cursor: default; }
  @media (hover: hover) { .tab:not([aria-disabled="true"]):hover { color: var(--fg); } }
  .tab:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: var(--radius-md); }
  @media (width < 1024px) { .tab { height: var(--row-touch, 44px); } }
  .src, .notes { margin: 0; color: var(--fg-muted); }
  .noline { margin: 0; padding: var(--size-6) 0; border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); }
  .reserve { display: grid; align-content: start; gap: var(--size-2); }
  .fail { padding: var(--size-4) 0; justify-items: start; }
</style>
