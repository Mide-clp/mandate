<!-- The credit beside a set of numbers, in the words CoinGecko's attribution guide gives: market and price numbers
     are credited to CoinGecko, on-chain numbers (pools, trades, holders) to GeckoTerminal. Shown close to the numbers,
     never for numbers that came from somewhere else. -->
<script lang="ts">
  let { kind }: { kind: 'price' | 'market' | 'onchain' } = $props();
  const UTM = '?utm_source=mandate&utm_medium=referral';
  const C = {
    price: ['Price data by', 'CoinGecko', 'https://www.coingecko.com'],
    market: ['Data provided by', 'CoinGecko', 'https://www.coingecko.com'],
    onchain: ['On-chain data provided by', 'GeckoTerminal', 'https://www.geckoterminal.com']
  } as const;
</script>

<p class="credit">{C[kind][0]} <a href={C[kind][2] + UTM} target="_blank" rel="noopener noreferrer">{C[kind][1]}<span class="sr"> (opens in a new tab)</span></a></p>

<style>
  .credit { font-size: 13px; color: var(--ink-3); margin: 10px 0 0; }
  .credit a { color: var(--ink-2); text-decoration: underline; text-underline-offset: 3px; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
</style>
