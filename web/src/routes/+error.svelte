<!-- No page at this address, or a page that failed to open. -->
<script lang="ts">
  import '$lib/styles/fonts.css';
  import '$lib/styles/paper.css';
  import { page } from '$app/state';
  import Shell from '$lib/kit/Shell.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  const missing = $derived(page.status === 404);
</script>

<svelte:head><title>{missing ? 'No page here' : 'Mandate could not open this page'} · Mandate</title></svelte:head>
<Shell>
  <header class="ph">
    <p class="eyebrow">{missing ? 'No page here' : 'Not opened'}</p>
    <h1 class="h1">{missing ? 'There is no page at this address.' : 'Mandate could not open this page just now.'}</h1>
    <p class="lede">{missing ? 'Enter a wallet or a coin in the field above, or go back to the start.' : 'Nothing was changed. Try again in a moment.'}</p>
    <p class="act"><a class="btn" href="/">Go to the start</a></p>
  </header>
  <Foot />
</Shell>

<style>
  .act { margin-top: 20px; }
</style>
