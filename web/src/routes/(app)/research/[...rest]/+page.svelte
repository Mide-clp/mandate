<!-- Addresses under /research that have moved or are for admin wallets only. A coin's research is on its one page;
     the list of deep dives is on Research; the pages for running Mandate open for an admin wallet and are no page
     at all for anyone else. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import { getSubject } from '$lib/research/api';
  import Foot from '$lib/kit/Foot.svelte';

  let missing = $state(false);
  $effect(() => {
    const rest = (page.params.rest ?? '').replace(/\/+$/, '');
    const [head, id] = rest.split('/');
    missing = false;
    if ((head === 'coin' || head === 'asset' || head === 'assets' || head === 'subjects') && id) {
      // a coin's own address, or the research's id for it
      if (/^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(id) || !/^[0-9a-f-]{36}$/i.test(id)) goto(`/coin/${encodeURIComponent(id)}`, { replaceState: true });
      else getSubject(id).then((s) => goto(s.subject.identifier ? `/coin/${encodeURIComponent(s.subject.identifier)}` : '/research', { replaceState: true }), () => (missing = true));
    } else if (head === 'deep-dives' || head === 'coins') goto(head === 'coins' ? '/research#coins' : '/research#dives', { replaceState: true });
    else if ((head === 'admin' || head === 'platform') && app.me?.role === 'admin') location.replace('/research/console.html?to=' + encodeURIComponent(page.url.pathname + page.url.search + page.url.hash));
    else missing = true;
  });
</script>

<svelte:head><title>{missing ? 'No page here' : 'Research'} · Mandate</title></svelte:head>
{#if missing}
  <header class="ph">
    <p class="eyebrow">No page here</p>
    <h1 class="h1">There is no page at this address.</h1>
    <p class="lede">Enter a wallet or a coin in the field above, or go back to the start.</p>
    <p class="act"><a class="btn" href="/">Go to the start</a></p>
  </header>
  <Foot />
{:else}
  <p class="wait">Opening…</p>
{/if}

<style>
  .act { margin-top: 20px; }
</style>
