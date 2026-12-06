<!-- More, the phone tab bar's last item: Record (on the phone, where the tab bar has no room for it), How it works,
     signing in, and Running Mandate for admin wallets. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { api, send, ApiError } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import Dialog from '$lib/kit/Dialog.svelte';
  import { short } from '$lib/format';
  import Icon from '$lib/kit/Icon.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  const L = $derived([
    ['/record', 'Record', 'Every call Mandate made, right or wrong'],
    ['/guide', 'How it works', 'From your coins to the result a week later'],
    ...(app.me?.role === 'admin' ? [['/admin', 'Running Mandate', 'Queue, controls and costs']] : [])
  ]);
  let dlg = $state(false);
  let busy = $state(false);
  let err = $state('');
  async function signOut() {
    await api('/auth/signout', send('POST')).catch(() => {});
    app.setWalletApp(null);
    await app.refresh();
    goto('/');
  }
  async function deleteData() {
    busy = true;
    err = '';
    try {
      await api('/api/me', send('DELETE'));
      app.setWalletApp(null);
      await app.refresh();
      dlg = false;
      goto('/');
    } catch (e) {
      err = e instanceof ApiError ? e.sentence : 'Mandate could not delete your data just now. Nothing was deleted. Try again.';
    }
    busy = false;
  }
</script>

<svelte:head><title>More · Mandate</title></svelte:head>
<p class="eyebrow">More</p>
<h1 class="h1">The rest of Mandate.</h1>
<div class="rows ml">{#each L as [href, a, b] (href)}<a {href} class:ph1={href === '/record'}><span><b>{a}</b><span>{b}</span></span><Icon name="right" /></a>{/each}</div>
<p class="si">
  {#if app.signedIn}<span class="muted">Signed in as <span class="mono">{short(app.wallet)}</span></span> <button class="btn" onclick={signOut}>Sign out</button><button class="btn" onclick={() => (dlg = true)}>Delete my data</button>
  {:else}<button class="btn" onclick={() => app.openSignIn()}>Sign in</button>{/if}
</p>
{#if app.signedIn}<p class="note">Mandate keeps your address, where you are signed in, the coins on your list, and the changes you made to a team's rules. It never has a key, an email or a name.</p>{/if}
<Foot />
{#if dlg}
  <Dialog title="Delete your sign-ins and your list?" onclose={() => (dlg = false)}>
    <p class="muted">Mandate deletes your sign-ins and the coins on your list, and signs you out. Changes you made to a team's rules stay in that team's record. Notes on coins stay; they are not about you.</p>
    {#if err}<p class="err" role="alert">{err}</p>{/if}
    <div class="acts"><button class="btn" onclick={() => (dlg = false)}>Keep them</button><button class="btn" disabled={busy} onclick={deleteData}>Delete</button></div>
  </Dialog>
{/if}

<style>
  .h1 { margin: 12px 0 20px; }
  .ml > a { grid-template-columns: 1fr auto; align-items: center; }
  /* Record has its own place in the desk bar; on the phone it is here */
  @media (min-width: 861px) { .ml > a.ph1 { display: none; } }
  .ml b { font: 500 20px var(--serif); display: block; }
  .ml span span { color: var(--ink-2); font-size: 14px; }
  .si { margin-top: 28px; display: flex; gap: 14px; align-items: center; flex-wrap: wrap; }
</style>
