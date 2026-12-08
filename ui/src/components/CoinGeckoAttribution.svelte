<!--
  CoinGeckoAttribution: an alias for the market-data credit.
  It renders Attribution with source="coingecko" ("Data provided by CoinGecko"). Thus a page that uses it shows an allowed form.
  Use Attribution in new code. Attribution also has the on-chain (GeckoTerminal) credit, the other text forms and the logo.
  Props: variant (full | compact), app (for the referral tag of the link), newTab (default true).
-->
<script lang="ts">
  import Attribution from './Attribution.svelte';
  let { variant = 'full', app, newTab = true }: { variant?: 'full' | 'compact'; app?: string; newTab?: boolean } = $props();
</script>

<Attribution source="coingecko" {variant} {app} {newTab} />
