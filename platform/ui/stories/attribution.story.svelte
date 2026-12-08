<script lang="ts" module>
  export const meta = { title: 'Attribution', group: 'Status', note: 'the CoinGecko and GeckoTerminal credits, text and logo' };
</script>
<script lang="ts">
  import { Attribution } from '../src';
</script>

<h2 class="t-label">Market data, text</h2>
<div class="col" data-block="market-text">
  <Attribution source="coingecko" app="tare" />
  <Attribution source="coingecko" words="price" app="tare" />
  <Attribution source="coingecko" words="source" app="tare" />
  <Attribution source="coingecko" words="api" app="tare" />
</div>

<h2 class="t-label">On-chain data, text</h2>
<div class="col" data-block="onchain-text">
  <Attribution source="geckoterminal" app="reckoner" />
  <Attribution source="geckoterminal" words="powered" app="reckoner" />
  <Attribution source="geckoterminal" words="source" app="reckoner" />
  <Attribution source="geckoterminal" words="api" app="reckoner" />
</div>

<h2 class="t-label">With the logo</h2>
<div class="col" data-block="logo">
  <Attribution source="coingecko" logo app="mandate" />
  <Attribution source="coingecko" words="price" logo app="mandate" />
  <Attribution source="geckoterminal" logo app="mandate" />
  <Attribution source="geckoterminal" words="powered" logo app="mandate" />
</div>

<h2 class="t-label">Full</h2>
<div class="row" data-block="full">
  <Attribution source="coingecko" variant="full" />
  <Attribution source="geckoterminal" variant="full" logo />
</div>

<h2 class="t-label">Beside the data</h2>
<figure class="fig">
  <div class="chart" aria-hidden="true"></div>
  <figcaption class="cap"><span class="t-caption muted">Prices for the last 7 days.</span><Attribution source="coingecko" words="price" /></figcaption>
</figure>

<style>
  .col { display: flex; flex-direction: column; align-items: flex-start; gap: var(--size-2); margin: var(--size-3) 0 var(--size-8); }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-4); margin: var(--size-3) 0 var(--size-8); }
  .fig { margin: var(--size-3) 0 var(--size-8); max-width: 560px; }
  .chart { height: 120px; border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-subtle); }
  .cap { display: flex; flex-wrap: wrap; justify-content: space-between; gap: var(--size-2); margin-top: var(--size-2); }
  .muted { color: var(--fg-muted); }
</style>
