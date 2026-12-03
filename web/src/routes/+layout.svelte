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
  import HelpLayer from '$lib/shell/HelpLayer.svelte';
  let { children } = $props();

  onMount(() => {
    app.initTheme();
    app.refresh().then(() => {
      // /?signin=1 opens the sign-in dialog (a link from anywhere, and the screenshots).
      const s = page.url.searchParams.get('signin');
      if (s === '1' && !app.signedIn) app.openSignIn();
    });
  });
</script>

{@render children()}
{#if app.signin.open}<SignIn />{/if}
<HelpLayer />
