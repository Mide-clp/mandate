<script lang="ts">
  let { extra = '' }: { extra?: string } = $props();
</script>

<p class="foot">{extra ? extra + ' · ' : ''}Not financial advice. Each note shows its date and its sources · Times are UTC · Data by CoinGecko API</p>
