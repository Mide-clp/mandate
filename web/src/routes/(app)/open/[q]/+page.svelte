<!-- Opening what was entered. The page changes to this at once, while Mandate finds out whether an address is a
     wallet, a coin or a Squads; then it gives way to that page. A read over 3 seconds says what it is doing, and a
     read that stops says so here, with Try again. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import Resets from '$lib/kit/Resets.svelte';
  import AnotherAddress from '$lib/kit/AnotherAddress.svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { looksLikeAddress } from '$lib/checkup';
  import { lookupHref, searchSpent, whatIs, enteredHref } from '$lib/lookup';
  import { short } from '$lib/format';
  import Foot from '$lib/kit/Foot.svelte';

  const q = $derived((page.params.q ?? '').trim());
  const isAddr = $derived(looksLikeAddress(q));
  const name = $derived(isAddr ? short(q) : q);
  let st = $state<'opening' | 'slow' | 'failed' | 'spent' | 'bad'>('opening');
  let turn = $state(0);

  $effect(() => {
    const want = q;
    void turn;
    st = 'opening';
    const slow = setTimeout(() => st === 'opening' && (st = 'slow'), 3000);
    const t0 = performance.now();
    (async () => {
      let href: string | null;
      if (looksLikeAddress(want)) {
        const r = await whatIs(want);
        href = !r ? null : r.kind === 'wallet' ? `/wallet/${encodeURIComponent(want)}` : r.kind === 'squads' ? `/check/${encodeURIComponent(want)}` : enteredHref(want);
        if (!r && !searchSpent()) return void (want === q && (st = 'failed'));
      } else href = await lookupHref(want);
      if (want !== q) return;
      console.info(`Mandate: found what "${name}" is in ${Math.round(performance.now() - t0)} ms`);
      if (searchSpent()) st = 'spent';
      else if (href) goto(href, { replaceState: true });
      else st = 'bad';
    })().finally(() => clearTimeout(slow));
    return () => clearTimeout(slow);
  });
</script>

<svelte:head><title>Opening {name} · Mandate</title></svelte:head>
{#if st === 'opening' || st === 'slow'}
  <header class="ph" aria-busy="true">
    <p class="eyebrow">Opening · <span class:mono={isAddr}>{name}</span></p>
    <h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Opening {name}</span></h1>
    <p class="lede say" role="status">{st === 'slow' ? (isAddr ? 'Reading this address from Solana…' : `Looking up ${name}…`) : ''}</p>
  </header>
  <div class="skrows" aria-hidden="true">{#each [0, 1, 2, 3] as i (i)}<div><span class="skel" style="width:{[18, 24, 15, 21][i]}%"></span><span class="skel" style="width:{[42, 35, 48, 30][i]}%"></span></div>{/each}</div>
{:else}
  <header class="ph">
    <p class="eyebrow">Not opened · <span class:mono={isAddr}>{name}</span></p>
    {#if st === 'spent'}
      <h1 class="h1">You've reached today's limit for lookups.</h1>
      <p class="lede">More lookups at <Resets />. {app.signedIn ? 'Your list and the pages already open still work.' : 'The pages already open still work.'}</p>
      <p class="act">{#if app.signedIn}<a class="btn go" href="/?tab=list">Open your list</a>{:else}<button class="btn go" onclick={() => app.openSignIn()}>Sign in to look up more coins today</button>{/if}</p>
    {:else if st === 'bad'}
      <h1 class="h1">Mandate cannot read that.</h1>
      <p class="lede">A Solana address is 32 to 44 letters and numbers. A coin name is short, like JUP.</p>
      <p class="act"><AnotherAddress /></p>
    {:else}
      <h1 class="h1">Mandate could not read this address just now.</h1>
      <p class="lede">Mandate got no answer about this address. Nothing was changed.</p>
      <p class="act"><button class="btn go" onclick={() => turn++}>Try again</button> <AnotherAddress /></p>
    {/if}
  </header>
  <Foot />
{/if}

<style>
  .say { min-height: 1.5em; }
  .act { margin-top: 20px; display: flex; gap: 10px; flex-wrap: wrap; }
</style>
