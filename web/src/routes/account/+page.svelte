<!-- S12 Account: the wallet you signed in with and the teams it belongs to; Sessions in the panel (closed until
     opened); what Mandate keeps about you below, with Delete my data in two steps (DELETE /api/me). Preferences are
     parked (HANDOFF 4 Dec): theme stays in the top bar and motion follows the system. Other sessions are not listed:
     the API keeps them but does not list them yet (API-GAPS), so the panel shows this one. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { api, send, ApiError } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Stage from '$lib/ui/Stage.svelte';
  import Dialog from '$lib/ui/Dialog.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import StatusPill from '$lib/ui/StatusPill.svelte';
  import type { Tool } from '$lib/ui/Rail.svelte';
  import { useScreen } from '$lib/ui/screen.svelte';
  import { short, plural } from '$lib/format';
  import '$lib/styles/screens/account.css';

  useScreen('account');
  const teams = $derived((app.me?.teams ?? []).filter((t) => !t.is_demo));
  const admin = $derived(app.me?.role === 'admin');
  // Admin is not linked until its usage, loops and teams are in the app (review 1, finding 2).
  const ADMIN_LINKED = false;
  const verdict = $derived(!app.loaded ? ' ' : app.signedIn ? (app.walletApp ? `Signed in with ${app.walletApp}.` : 'Signed in.') : 'You are not signed in.');
  const sub = $derived(app.signedIn ? `Address ${short(app.wallet)}. ${teams.length === 0 ? 'This wallet is not in a team yet.' : `You are in ${plural(teams.length, 'team', 'teams')}.`}` : 'Sign in to see your teams. You sign a message, not a transaction. No key, no fee.');
  let busy = $state(false);
  let settings = $state(false);
  let dialog = $state<null | 'signout' | 'del1' | 'del2'>(null);
  let err = $state('');
  async function signOut() {
    busy = true;
    await api('/auth/signout', send('POST')).catch(() => {});
    app.setWalletApp(null);
    await app.refresh();
    busy = false;
    dialog = null;
    goto('/');
  }
  async function deleteData() {
    busy = true;
    err = '';
    try {
      await api('/api/me', send('DELETE'));
      app.setWalletApp(null);
      await app.refresh();
      dialog = null;
      goto('/');
    } catch (e) {
      err = e instanceof ApiError ? e.sentence : 'Mandate could not delete your data just now. Nothing was deleted. Try again.';
    } finally {
      busy = false;
    }
  }
  const tools = $derived<Tool[]>(app.signedIn ? [
    { id: 'settings', label: 'Where you are signed in', key: 'S', icon: 'controls', show: true, pressed: settings, onclick: () => (settings = !settings) },
    { id: 'signout', label: 'Sign out', key: 'O', icon: 'out', show: true, onclick: () => (dialog = 'signout') }
  ] : []);
  const KEPT: [string, string][] = [['Your address', 'So Mandate knows which teams are yours.'], ['Where you are signed in', 'Which browsers you are signed in on, and since when.'], ['Your changes to a team', 'Which rules or switches you changed, and when. Every member of that team can see these.']];
  const NEVER: [string, string][] = [['A private key', 'You sign in by signing a message. It moves nothing.'], ['Your email or name', 'Mandate never asks for them.'], ['Anything from another team', 'Each team sees only its own treasury.']];
</script>

<PublicFrame scope="account" title="Account · Mandate">
  <Screen title="Account" {verdict} {sub} panelKey={settings ? 'sessions' : null} panelTitle="Where you are signed in" panel={settings ? panelBody : undefined} onclose={() => (settings = false)}>
    {#snippet acts()}
      {#if app.signedIn}<button class="btn alt" disabled={busy} onclick={() => (dialog = 'signout')}>Sign out</button>{:else if app.loaded}<button class="btn" onclick={() => app.openSignIn()}><Icon name="wallet" />Sign in with a Solana wallet</button>{/if}
    {/snippet}
    {#if app.signedIn}
      <Stage {tools} label="Your account">
        <div class="card">
          <div class="wal"><span class="av"><Icon name="wallet" /></span><div><span class="lab">Address</span><span class="addr">{short(app.wallet)}</span><p class="sub">You signed in{app.walletApp ? ` with ${app.walletApp}` : ''} by signing a message. No money moved.</p></div></div>
          <div class="sect"><h2>Your teams <span>{teams.length ? `${teams.length} with this wallet` : 'none yet'}</span></h2>
            <div class="list">
              {#each teams as t, i (t.id)}<a class="tm" href="/t/{t.id}"><span class="ic">{t.name[0]}</span><span><b>{t.name}</b><small>Member{i === 0 ? '' : ''}</small></span><span class="st"></span><Icon name="right" /></a>{/each}
              {#if !teams.length}<div class="none"><p>You have no teams yet. A team appears here when this wallet is a member of a Squads that uses Mandate.</p>{#if app.demoId}<a class="btn" href="/t/{app.demoId}">Look at the example team<Icon name="right" /></a>{/if}</div>{/if}
              {#if admin && ADMIN_LINKED}<a class="tm op" href="/admin"><span class="ic"><Icon name="controls" /></span><span><b>Service operator</b><small>This wallet can run the shared service. You never see a team's money there.</small></span><span class="st"><StatusPill text="Admin" kind="warn" help={false} /></span><Icon name="right" /></a>{/if}
            </div></div>
        </div>
      </Stage>
      <div class="below"><section class="sheet" aria-label="What Mandate keeps about you"><div class="bar"><span>What Mandate keeps about you</span></div>
        <div class="keeps">
          <div><span class="lab">Kept</span><ul>{#each KEPT as [a, b] (a)}<li><span class="mk"><Icon name="check" /></span><span>{a}<small>{b}</small></span></li>{/each}</ul></div>
          <div><span class="lab">Never held</span><ul>{#each NEVER as [a, b] (a)}<li><span class="mk no"><Icon name="minus" /></span><span>{a}<small>{b}</small></span></li>{/each}</ul></div>
          <div class="del"><button class="btn ghost-danger" onclick={() => (dialog = 'del1')}>Delete my data</button><p>This deletes your sign-ins. Changes you made to a team stay on that team's list of who changed what.</p></div>
        </div></section></div>
    {/if}
  </Screen>
</PublicFrame>

{#snippet panelBody()}
  <div><div class="lab">Where you are signed in</div>
    <div class="ses" style="display:flex;justify-content:space-between;align-items:center;gap:8px;margin-top:6px"><b style="font-weight:500">This browser</b><StatusPill text="This one" kind="ok" /></div></div>
  <div style="display:flex;gap:8px;align-items:center"><button class="btn alt" onclick={() => (dialog = 'signout')}>Sign out</button><span class="faint" style="font-size:13px">Signing out only signs this browser out.</span></div>
{/snippet}

{#if dialog === 'signout'}
  <Dialog title="Sign out of Mandate?" onclose={() => (dialog = null)}>
    <p class="muted">You can sign in again at any time with the same wallet.</p>
    {#snippet actions()}<button class="btn alt" onclick={() => (dialog = null)}>Stay signed in</button><button class="btn" disabled={busy} onclick={signOut}>Sign out</button>{/snippet}
  </Dialog>
{:else if dialog === 'del1'}
  <Dialog kicker="Delete my data, step 1 of 2" title="Delete what Mandate keeps about you?" onclose={() => (dialog = null)}>
    <p class="muted">Your sessions and sign-in records go. The record of changes you made in a team stays, so the other members can still see what happened.</p>
    {#snippet actions()}<button class="btn alt" onclick={() => (dialog = null)}>Keep my data</button><button class="btn danger" onclick={() => (dialog = 'del2')}>Go to step 2</button>{/snippet}
  </Dialog>
{:else if dialog === 'del2'}
  <Dialog kicker="Delete my data, step 2 of 2" title="This cannot be undone" onclose={() => (dialog = null)}>
    <p class="say">The sessions and sign-in records of <span class="addr">{short(app.wallet)}</span> will be deleted now. You will be signed out.</p>
    <p class="muted">Your teams keep working. Nothing in Squads changes.</p>
    {#if err}<p class="say" style="color:var(--stamp)">{err}</p>{/if}
    {#snippet actions()}<button class="btn alt" onclick={() => (dialog = null)}>Keep my data</button><button class="btn danger" disabled={busy} onclick={deleteData}>Delete my data</button>{/snippet}
  </Dialog>
{/if}
