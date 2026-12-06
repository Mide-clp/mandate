<!-- The credit beside a set of numbers: the platform's Attribution, in the words CoinGecko's attribution guide gives,
     dressed in Mandate's own type. Market and price numbers are credited to CoinGecko; on-chain numbers (pools,
     trades, holders, token details) to GeckoTerminal. Shown close to the numbers, never for numbers from elsewhere. -->
<script lang="ts">
  import Attribution from '@platform/ui/components/Attribution.svelte';
  let { kind }: { kind: 'price' | 'market' | 'onchain' } = $props();
</script>

<p class="credit">
  {#if kind === 'onchain'}<Attribution source="geckoterminal" app="mandate" />
  {:else}<Attribution source="coingecko" words={kind === 'price' ? 'price' : 'provided'} app="mandate" />{/if}
</p>

<style>
  .credit { margin: 10px 0 0; font-size: 13px; --fg-muted: var(--ink-3); --fg: var(--ink-2); --border: var(--rule-2); --size-6: 20px; --radius-sm: 3px; }
  .credit :global(.sr-only) { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
</style>
