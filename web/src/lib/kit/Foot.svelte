<!-- The line under every page. The credit is one of the forms CoinGecko's attribution guide gives, linked; the credit
     for a set of numbers also sits beside those numbers on the pages that show them. -->
<script lang="ts">
  let { extra = '' }: { extra?: string } = $props();
</script>

<p class="foot">{extra ? extra + ' · ' : ''}Not financial advice. Each note shows its date and its sources · Times are UTC · Powered by <a href="https://www.coingecko.com/en/api/?utm_source=mandate&utm_medium=referral" target="_blank" rel="noopener noreferrer">CoinGecko API<span class="vh"> (opens in a new tab)</span></a></p>
