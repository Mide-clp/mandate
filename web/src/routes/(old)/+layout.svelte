<script lang="ts">
  import '$lib/styles/fonts.css';
  import '$lib/styles/tokens.css';
  import '$lib/styles/platform-bridge.css';
  import '$lib/styles/app.css';
  import '$lib/styles/additions.css';
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import SignIn from '$lib/shell/SignIn.svelte';
  import Setup from '$lib/shell/Setup.svelte';
  import { goto, beforeNavigate } from '$app/navigation';
  import { setHelp } from '@platform/ui/context/help.svelte';
  import { setGlossary } from '@platform/ui/context/glossary.svelte';
  import { helpSetup, helpFor, helpPage } from '$lib/helpFor';
  let { children } = $props();
  // S00: while a key is missing every page is the setup screen; once the keys are in, the ready state, until Go to Home
  let wasSetup = $state(false);
  let ready = $state(false);
  $effect(() => {
    if (app.setup) wasSetup = true;
    else if (wasSetup && app.mode) ready = true;
  });
  function home() {
    ready = false;
    wasSetup = false;
    app.refresh();
    goto('/');
  }
  const hs = helpSetup();
  setHelp(hs.entries, hs.options);
  setGlossary(hs.glossary);
  // for the help checks (web/tests/help-check.mjs): which labels have a sentence on this page
  if (typeof window !== 'undefined') (window as unknown as { __help: unknown }).__help = { helpFor, page: () => helpPage(page.route.id) };

  beforeNavigate((n) => {
    if (n.to && !n.to.route.id?.startsWith('/(old)') && n.type !== 'leave') {
      n.cancel();
      location.href = n.to.url.href;
    }
  });
  onMount(() => {
    Promise.resolve().then(() => {
      // /?signin=1 opens the sign-in dialog (a link from anywhere, and the screenshots).
      const s = page.url.searchParams.get('signin');
      if (s === '1' && !app.signedIn) app.openSignIn();
    });
  });
</script>

{#if app.setup || ready}
  <Setup {ready} onhome={home} />
{:else if app.loaded}
  {@render children()}
  {#if app.signin.open}<SignIn />{/if}
{/if}
