<script lang="ts" module>
  export const meta = { title: 'CoinGeckoAttribution', group: 'Status', note: 'Data by CoinGecko API, full and compact' };
</script>
<script lang="ts">
  import { BlockHead, CoinGeckoAttribution } from '../src';
</script>

<BlockHead label="Full" meta="a page foot or a Guide's data sources part" />
<div class="row"><CoinGeckoAttribution /></div>
<BlockHead label="Compact" meta="under a chart or a table" />
<figure class="fig">
  <div class="chart" aria-hidden="true"></div>
  <figcaption class="cap"><span class="t-caption muted">Prices for the last 7 days.</span><CoinGeckoAttribution variant="compact" /></figcaption>
</figure>

<style>
  .row { margin: var(--size-3) 0 var(--size-8); }
  .fig { margin: var(--size-3) 0 var(--size-8); max-width: 560px; }
  .chart { height: 120px; border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-subtle); }
  .cap { display: flex; flex-wrap: wrap; justify-content: space-between; gap: var(--size-2); margin-top: var(--size-2); }
  .muted { color: var(--fg-muted); }
</style>
