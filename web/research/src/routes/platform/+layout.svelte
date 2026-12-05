<!--
  Settings, notifications and spend: admin pages in Mandate's frame (lib/mandate/Frame.svelte), like every page under
  /research/admin. Only an admin wallet opens them.
-->
<script lang="ts">
  import { page } from '$app/state';
  import { screenTitle } from '#lib/nav/title.svelte';
  import { PLATFORM_NAV } from '#lib/platform/nav';
  import Frame from '#lib/mandate/Frame.svelte';
  import { who } from '#lib/mandate/me.svelte';

  let { children } = $props();
  who.start();
  const path = $derived(page.url.pathname.replace(/\/$/, '') || '/');
  const current = $derived(PLATFORM_NAV.find((n) => (n.href === '/research/platform' ? path === '/research/platform' : path === n.href || path.startsWith(`${n.href}/`))));
  const title = $derived(screenTitle.value || current?.label || 'Settings');
  $effect(() => { document.documentElement.dataset.frame = 'platform'; return () => { delete document.documentElement.dataset.frame; }; });
</script>

<svelte:head><title>{title} · Mandate</title></svelte:head>

<Frame crumb={title}>
  {#if !who.known}
    <main class="only" id="content" tabindex="-1" aria-busy="true"></main>
  {:else if !who.admin}
    <main class="only" id="content" tabindex="-1">
      <h1 class="t-h1">This page is for admin wallets.</h1>
      <p class="t-body muted">It holds the settings and the costs of running Mandate. {who.wallet ? 'The wallet you signed in with is not an admin wallet.' : 'Sign in with an admin wallet to open it.'}</p>
      <p><a class="lnk" href="/research">Back to Research</a>{#if !who.wallet} · <a class="lnk" href="/?signin=1">Sign in with your wallet</a>{/if}</p>
    </main>
  {:else}
    <div class="platform" data-layout="platform"><div class="content">{@render children()}</div></div>
  {/if}
</Frame>

<style>
  .platform { background: var(--bg-app); }
  .content { min-width: 0; }
  .only { padding: var(--space-page) var(--space-gutter); display: grid; gap: var(--size-3); max-width: 640px; outline: none; }
  .lnk { color: var(--fg); text-decoration: underline; text-underline-offset: 3px; }
</style>
