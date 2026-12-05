<!--
  SessionMark: the top bar's sign-in marker, a small lock beside the guide link. Signed in: an open lock that links to
  Settings, Connections (where Sign out lives), its tip and name saying until when. Signed out: a closed lock button
  that opens the sign-in dialog. Before GET /api/session answers it renders nothing, so the bar never flickers a wrong
  state. The words are the accessible name (and the TipLayer tip via data-tip); the glyph is decoration.
  Props: hand (44 px target on the phone bar).
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import Glyph from '#lib/components/Glyph.svelte';
  import { session, untilText } from '#lib/api/session.svelte';
  let { hand = false }: { hand?: boolean } = $props();
  const words = $derived(session.signedIn ? `Signed in until ${untilText(session.expiresAt)}` : 'Signed out: changes will ask for the API token');
  async function signIn() {
    if (await session.requestSignIn()) toast(`Signed in until ${untilText(session.expiresAt)}.`);
  }
</script>

{#if session.known}
  {#if session.signedIn}
    <a class="mark" class:hand href="/research/platform/settings#connections" data-component="SessionMark" data-signed-in="true" aria-label={words} data-tip={words}><Glyph name="lock-open" size={hand ? 20 : 16} /></a>
  {:else}
    <button type="button" class="mark" class:hand data-component="SessionMark" data-signed-in="false" aria-label={words} data-tip={words} onclick={signIn}><Glyph name="lock" size={hand ? 20 : 16} /><span class="dot" aria-hidden="true"></span></button>
  {/if}
{/if}

<style>
  .mark { position: relative; display: grid; place-items: center; width: var(--size-8); height: var(--size-8); border-radius: var(--radius-pill); color: var(--fg-muted); cursor: pointer; flex: none; }
  .mark.hand { width: var(--row-touch); height: var(--row-touch); }
  .mark[data-signed-in="true"] { color: var(--fg-success); }
  @media (hover: hover) { .mark:hover { color: var(--fg); background: var(--bg-element-hover); } }
  .mark:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .dot { position: absolute; top: 6px; right: 6px; width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--solid-warning); box-shadow: 0 0 0 2px var(--bg-app); }
  .hand .dot { top: 10px; right: 10px; }
</style>
