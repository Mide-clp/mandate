<script lang="ts">
  import '$lib/styles/fonts.css';
  import '$lib/styles/paper.css';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import Shell from '$lib/kit/Shell.svelte';
  import Setup from '$lib/kit/Setup.svelte';
  import SignIn from '$lib/kit/SignIn.svelte';
  let { children } = $props();

  // While a key is missing, every page is the setup screen. With all keys, the ready state shows until Open Mandate.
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
  // /?signin=1 opens the sign-in dialog, from a link on any page.
  $effect(() => {
    if (app.loaded && !app.signedIn && page.url.searchParams.get('signin') === '1' && !app.signin.open) app.openSignIn();
  });
  // Screens with the other stylesheet load it themselves. Thus the two stylesheets never apply together.
</script>

{#if app.setup || ready}
  <Shell bare><Setup {ready} onhome={home} /></Shell>
{:else}
  <!-- The frame shows at once. The page inside waits until Mandate knows the visitor.
       Thus it never changes from the front door to a wallet. A slow answer shows grey bars, never an empty screen. -->
  <Shell>
    {#if app.loaded}{@render children()}
    {:else}
      <header class="ph" aria-busy="true"><h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Opening Mandate</span></h1></header>
      <div class="skrows" aria-hidden="true">{#each [0, 1, 2] as i (i)}<div><span class="skel" style="width:{[18, 24, 15][i]}%"></span><span class="skel" style="width:{[42, 35, 48][i]}%"></span></div>{/each}</div>
    {/if}
  </Shell>
  {#if app.loaded && app.signin.open}<SignIn />{/if}
{/if}
