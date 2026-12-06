<!--
  CoinGeckoAttribution: the earlier name for the market-data credit. It now renders Attribution with
  source="coingecko" ("Data provided by CoinGecko"), so a page that still uses it carries an allowed form.
  New code uses Attribution, which also has the on-chain (GeckoTerminal) credit, the other text forms and the logo.
  Props: variant (full | compact), app (for the link's referral tag), newTab (default true).
-->
<script lang="ts">
  import Attribution from './Attribution.svelte';
  let { variant = 'full', app, newTab = true }: { variant?: 'full' | 'compact'; app?: string; newTab?: boolean } = $props();
</script>

<Attribution source="coingecko" {variant} {app} {newTab} />
