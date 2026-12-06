<!--
  The frame of every Research page: Mandate's top bar and the local bar (lib/mandate/Frame.svelte), then the screen
  as it is. The pages under /research/admin and /research/platform carry limits, AI names and controls, so only an
  admin wallet opens them. Key ? opens the shortcut sheet.
-->
<script lang="ts">
  import { page } from '$app/state';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { screenFor, titleFor, onScreen } from '#lib/nav/screens';
  import { screenTitle } from '#lib/nav/title.svelte';
  import { LAST_ROUTE_KEY } from '#lib/shell/apps';
  import Frame from '#lib/mandate/Frame.svelte';
  import { who } from '#lib/mandate/me.svelte';
  import ShortcutSheet from '#lib/shell/ShortcutSheet.svelte';

  let { children } = $props();
  who.start();
  let sheetOpen = $state(false);

  const path = $derived(page.url.pathname);
  const hit = $derived(screenFor(path));
  const own = $derived(!!hit && onScreen.has(hit.screen.id));
  const title = $derived(hit && screenTitle.value ? screenTitle.value : titleFor(path));
  const home = $derived(path.replace(/\/$/, '') === '/research');
  const dives = $derived(path.replace(/\/$/, '') === '/research/deep-dives');
  // every page in this build is for admin wallets
  const forAdmin = true;
  $effect(() => { const to = path + page.url.search; try { localStorage.setItem(LAST_ROUTE_KEY, to); } catch { /* private mode */ } });
  $effect(() => shortcuts.register({ key: '?', scope: 'global', run: () => { if (who.admin) sheetOpen = true; } }));
</script>

<svelte:head>
  <title>{home ? 'Research' : dives ? 'Deep dives' : title} · Mandate</title>
</svelte:head>

<Frame crumb={home ? '' : dives ? 'Deep dives' : title}>
  {#if forAdmin && !who.known}
    <main class="legacy" id="content" tabindex="-1" aria-busy="true"></main>
  {:else if forAdmin && !who.admin}
    <main class="legacy only" id="content" tabindex="-1">
      <h1 class="t-h1">This page is not available for your wallet.</h1>
      <p><a class="lnk" href="/research">Back to Research</a>{#if !who.wallet} · <a class="lnk" href="/?signin=1">Sign in with your wallet</a>{/if}</p>
    </main>
  {:else if own || home || dives}{@render children()}
  {:else}<main class="legacy" aria-label={who.admin ? 'Content' : 'Research'} id="content" tabindex="-1">{@render children()}</main>{/if}
</Frame>
{#if who.admin}<ShortcutSheet bind:open={sheetOpen} />{/if}

<style>
  .legacy { display: block; padding: 0 var(--space-gutter) var(--space-page); outline: none; }
  .only { padding-top: var(--space-page); display: grid; gap: var(--size-3); max-width: 640px; }
  .lnk { color: var(--fg); text-decoration: underline; text-underline-offset: 3px; }
  @media (--bp-sm) { .legacy { padding: 0 var(--space-gutter-desk) var(--space-page); } .legacy.only { padding-top: var(--space-page); } }
</style>
