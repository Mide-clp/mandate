<script lang="ts">
  import '$lib/styles/fonts.css';
  import '$lib/styles/paper.css';
  import { beforeNavigate, goto } from '$app/navigation';
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import Shell from '$lib/kit/Shell.svelte';
  import Setup from '$lib/kit/Setup.svelte';
  import SignIn from '$lib/kit/SignIn.svelte';
  let { children } = $props();

  // while a key is missing every page is the setup screen; once the keys are in, the ready state, until Open Mandate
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
  // /?signin=1 opens the sign-in dialog (a link from anywhere)
  $effect(() => {
    if (app.loaded && !app.signedIn && page.url.searchParams.get('signin') === '1' && !app.signin.open) app.openSignIn();
  });
  // screens still on the earlier look load on their own, so the two stylesheets never meet
  beforeNavigate((n) => {
    if (n.to?.route.id?.startsWith('/(old)') && n.type !== 'leave') {
      n.cancel();
      location.href = n.to.url.href;
    }
  });
</script>

{#if app.setup || ready}
  <Shell bare><Setup {ready} onhome={home} /></Shell>
{:else if app.loaded}
  <Shell>{@render children()}</Shell>
  {#if app.signin.open}<SignIn />{/if}
{/if}
