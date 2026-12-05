<!--
  SessionRow: "This browser" at the head of Settings, Connections. Signed in: an open lock, "Signed in until <date>",
  how it works in one plain line, and Sign out of this browser (DELETE /api/session; the next change asks for the token
  again). Signed out: a closed lock, what will happen on the first change, and Sign in (the one sign-in dialog).
  Scripts and curl keep using the bearer token; that is said once here so nobody hunts for a second setting.
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import { MediaQuery } from 'svelte/reactivity';
  import Button from '#lib/components/Button.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { session, untilText } from '#lib/api/session.svelte';
  const desk = new MediaQuery('(width >= 1024px)', true);
  let busy = $state(false);
  let error = $state<string | null>(null);

  async function signOut() {
    busy = true; error = null;
    try { await session.signOut(); toast('Signed out of this browser. The next change will ask for the API token.'); }
    catch (e) { error = `Could not sign out: ${(e as Error).message}.`; }
    finally { busy = false; }
  }
  async function signIn() {
    if (await session.requestSignIn()) toast(`Signed in until ${untilText(session.expiresAt)}.`);
  }
</script>

<div class="row" data-component="SessionRow" data-signed-in={session.known ? String(session.signedIn) : 'unknown'}>
  <span class="seal" aria-hidden="true"><Glyph name={session.signedIn ? 'lock-open' : 'lock'} size={20} /></span>
  <div class="who">
    <span class="t-body name">This browser</span>
    {#if !session.known}
      <span class="t-secondary muted">Checking the sign-in...</span>
    {:else if session.signedIn}
      <span class="t-secondary state"><strong>Signed in until {untilText(session.expiresAt)}</strong></span>
      <span class="t-caption muted">Changes from here need no token until then. Scripts and curl still send the bearer token.</span>
    {:else}
      <span class="t-secondary state">Not signed in</span>
      <span class="t-caption muted">Your first change asks for the API token once; this browser then stays signed in for 7 days.</span>
    {/if}
    {#if error}<span class="t-caption err" role="status">{error}</span>{/if}
  </div>
  <div class="act">
    {#if session.known && session.signedIn}
      <Button size={desk.current ? 'md' : 'lg'} variant="neutral" glyph="lock" pending={busy} pendingLabel="Signing out..." onclick={signOut}>Sign out of this browser</Button>
    {:else if session.known}
      <Button size={desk.current ? 'md' : 'lg'} variant="neutral" glyph="lock-open" allowWhilePaused onclick={signIn}>Sign in</Button>
    {/if}
  </div>
</div>

<style>
  .row { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: var(--size-2) var(--size-3); align-items: center; padding: var(--size-3) 0; border-top: 1px solid var(--border-subtle); margin-bottom: var(--size-3); }
  .seal { display: grid; place-items: center; width: 40px; height: 40px; border-radius: var(--radius-pill); background: var(--bg-element); color: var(--fg-muted); }
  .row[data-signed-in="true"] .seal { background: var(--bg-success-subtle); color: var(--fg-success); }
  .who { display: grid; gap: 2px; min-width: 0; }
  .name { font-weight: 500; }
  .state strong { font-weight: 500; }
  .muted { color: var(--fg-muted); }
  .err { color: var(--fg-danger); }
  @media (width < 640px) {
    .row { grid-template-columns: auto minmax(0, 1fr); }
    .act { grid-column: 1 / -1; }
    .act :global(.btn) { width: 100%; }
  }
</style>
