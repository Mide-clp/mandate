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
  import { setHelp } from '@platform/ui/context/help.svelte';
  import { setGlossary } from '@platform/ui/context/glossary.svelte';
  import { helpSetup, helpFor, helpPage } from '$lib/helpFor';
  let { children } = $props();
  const hs = helpSetup();
  setHelp(hs.entries, hs.options);
  setGlossary(hs.glossary);
  // for the help checks (web/tests/help-check.mjs): which labels have a sentence on this page
  if (typeof window !== 'undefined') (window as unknown as { __help: unknown }).__help = { helpFor, page: () => helpPage(page.route.id) };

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
