<!-- S12 Account. Slice 1: who is signed in, their teams, and sign out. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { api, send } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { short, plural } from '$lib/format';
  const teams = $derived((app.me?.teams ?? []).filter((t) => !t.is_demo));
  const verdict = $derived(!app.loaded ? ' ' : app.signedIn ? (app.walletApp ? `Signed in with ${app.walletApp}.` : 'Signed in.') : 'You are not signed in.');
  const sub = $derived(app.signedIn ? `Wallet ${short(app.wallet)}. You are in ${teams.length === 0 ? 'no team yet' : plural(teams.length, 'team', 'teams')}.` : 'Sign in with a wallet that can sign for your Squads to see your teams.');
  let busy = $state(false);
  async function signOut() {
    busy = true;
    await api('/auth/signout', send('POST')).catch(() => {});
    app.setWalletApp(null);
    await app.refresh();
    busy = false;
    goto('/');
  }
</script>

<PublicFrame scope="account" title="Account · Mandate">
  <Screen title="Account" {verdict} {sub}>
    {#snippet acts()}
      {#if app.signedIn}<button class="btn alt" disabled={busy} onclick={signOut}>Sign out</button>{:else if app.loaded}<button class="btn" onclick={() => app.openSignIn()}><Icon name="wallet" />Sign in</button>{/if}
    {/snippet}
    {#if app.signedIn}
      <section class="sheet" aria-label="Your teams">
        <div class="bar"><span>Your teams</span></div>
        {#if teams.length}
          <div class="tl-teams">{#each teams as t (t.id)}<a href="/t/{t.id}"><span><b>{t.name}</b><small class="faint">Member</small></span><Icon name="right" /></a>{/each}</div>
        {:else}
          <div class="pad"><p class="say">This wallet is not in a team on Mandate yet.</p><a class="link" href="/#connect">Connect your Squads</a></div>
        {/if}
      </section>
      <div class="below"><Building what="Sessions, preferences, what Mandate keeps about you, and deleting your data." /></div>
    {/if}
  </Screen>
</PublicFrame>

<style>
  .tl-teams { display: grid; }
  .tl-teams a { display: grid; grid-template-columns: 1fr 16px; align-items: center; gap: 12px; min-height: 56px; padding: 8px 16px; text-decoration: none; }
  .tl-teams a + a { border-top: 1px solid var(--rule); }
  .tl-teams a:hover { background: var(--stock); }
  .tl-teams span { display: grid; }
  .tl-teams small { font-size: 13px; }
  .tl-teams :global(svg) { width: 16px; height: 16px; color: var(--ink-faint); }
</style>
