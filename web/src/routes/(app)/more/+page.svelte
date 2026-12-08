<!-- More, the last item of the phone tab bar: Record, How it works, and sign-in.
     Record is here because the phone tab bar has no room for it. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { api, send } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import DeleteData from '$lib/kit/DeleteData.svelte';
  import { short } from '$lib/format';
  import Icon from '$lib/kit/Icon.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  const L = $derived([
    ['/record', 'Record', 'Every call on your coins, checked after 7 days'],
    ['/guide', 'How it works', 'From your coins to the result a week later'],
  ]);
  async function signOut() {
    await api('/auth/signout', send('POST')).catch(() => {});
    app.setWalletApp(null);
    await app.refresh();
    goto('/');
  }
</script>

<svelte:head><title>More · Mandate</title></svelte:head>
<p class="eyebrow">More</p>
<h1 class="h1">The rest of Mandate.</h1>
<div class="rows ml">{#each L as [href, a, b] (href)}<a {href} class:ph1={href === '/record'}><span><b>{a}</b><span>{b}</span></span><Icon name="right" /></a>{/each}</div>
<section class="sec yd" id="your-data">
<header><h2 class="h2">Your data</h2></header>
{#if app.signedIn}<p class="note">Mandate keeps your address, where you are signed in, the coins on your list, and the changes you made to a team's rules. It never has a key, an email or a name.</p>{/if}
<p class="si">
  {#if app.signedIn}<span class="muted">Signed in as <span class="mono">{short(app.wallet)}</span></span> <button class="btn" onclick={signOut}>Sign out</button><DeleteData />
  {:else}<button class="btn" onclick={() => app.openSignIn()}>Sign in</button>{/if}
</p>
</section>
<Foot />

<style>
  .h1 { margin: 12px 0 20px; }
  .ml > a { grid-template-columns: 1fr auto; align-items: center; }
  /* Record has its own place in the desk bar. On a phone, it is here. */
  @media (min-width: 861px) { .ml > a.ph1 { display: none; } }
  .ml b { font: 500 20px var(--serif); display: block; }
  .ml span span { color: var(--ink-2); font-size: 14px; }
  .yd { margin-top: 36px; }
  .si { margin-top: 16px; display: flex; gap: 14px; align-items: center; flex-wrap: wrap; }
</style>
