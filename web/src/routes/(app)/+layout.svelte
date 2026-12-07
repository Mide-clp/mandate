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
</script>

{#if app.setup || ready}
  <Shell bare><Setup {ready} onhome={home} /></Shell>
{:else}
  <!-- the frame shows at once; the page inside waits until Mandate knows who is looking, so it never flips from the
       front door to a wallet. A slow answer shows the frame with grey bars, never an empty screen. -->
  <Shell>
    {#if app.loaded}{@render children()}
    {:else}
      <header class="ph" aria-busy="true"><h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Opening Mandate</span></h1></header>
      <div class="skrows" aria-hidden="true">{#each [0, 1, 2] as i (i)}<div><span class="skel" style="width:{[18, 24, 15][i]}%"></span><span class="skel" style="width:{[42, 35, 48][i]}%"></span></div>{/each}</div>
    {/if}
  </Shell>
  {#if app.loaded && app.signin.open}<SignIn />{/if}
{/if}
