<!-- The frame every page shares: the name, one field for a wallet or a coin (key /), five places and More; on the
     phone a tab bar of four places and More, where Record is the first row. Squads is a place of its own, next to
     Your coins. No place lists coins the person did not bring. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { page } from '$app/state';
  import { afterNavigate } from '$app/navigation';
  import { app } from '$lib/state/app.svelte';
  import { view } from '$lib/state/view.svelte';
  import Icon from './Icon.svelte';
  import Lookup from './Lookup.svelte';
  import WalletSwitch from './WalletSwitch.svelte';
  import Undo from './Undo.svelte';
  import type { IconName } from './icons';

  let { bare = false, children }: { bare?: boolean; children: Snippet } = $props();

  /** The place a path belongs to; a coin's page belongs to the place it was opened from. */
  function placeOf(p: string): string {
    if (p === '/') return view.address ? 'coins' : 'door';
    if (p.startsWith('/wallet')) return 'coins';
    if (p.startsWith('/coin')) return 'coin';
    if (p.startsWith('/research')) return 'research';
    if (p.startsWith('/activity')) return 'activity';
    if (p.startsWith('/record')) return 'record';
    if (p.startsWith('/check')) return 'squads';
    if (p.startsWith('/guide')) return 'how';
    if (p.startsWith('/more')) return 'more';
    return '';
  }
  // the place a coin's page was opened from: Your coins (the wallet, the list, the door) or else Research
  let cameFrom = $state<string | null>(null);
  afterNavigate((nav) => {
    const f = nav.from?.url?.pathname;
    if (f && placeOf(f) !== 'coin') cameFrom = placeOf(f);
  });
  const id = $derived.by(() => {
    const p = page.url.pathname;
    if (p.startsWith('/coin')) return cameFrom ? (cameFrom === 'coins' || cameFrom === 'door' ? 'coins' : 'research') : view.address ? 'coins' : 'research';
    return placeOf(p);
  });
  const NAV = $derived<[string, string, string, IconName][]>([
    ['coins', 'Your coins', view.home, 'wallet'],
    ['squads', 'Squads', '/check', 'people'],
    ['research', 'Research', '/research', 'book'],
    ['activity', 'Activity', '/activity', 'pulse'],
    ['record', 'Record', '/record', 'list']
  ]);
  const MORE = $derived<[string, string, string, string][]>([
    ['how', 'How it works', '/guide', 'From your coins to the result, step by step'],
    ['more', 'Your data', '/more', 'Sign in or out, and delete your data']
  ]);
  // signed out, the front door is where Your coins starts, so it lights there too
  const cur = (x: string) => (id === x || (x === 'coins' && id === 'door') ? 'page' : undefined);
  const inMore = $derived(MORE.some(([m]) => m === id));

  let more = $state(false);
  let searching = $state(false);
  let barlook = $state<ReturnType<typeof Lookup>>();
  afterNavigate(() => {
    more = false;
    searching = false;
  });

  function keydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      more = false;
      searching = false;
    }
    const el = document.activeElement;
    if (e.key === '/' && !(el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement)) {
      const i = document.querySelector<HTMLInputElement>('.look input');
      if (i) {
        e.preventDefault();
        if (matchMedia('(max-width: 1040px)').matches && id !== 'door') searching = true;
        setTimeout(() => (id === 'door' ? i.focus() : barlook?.focus()));
      }
    }
  }
</script>

<svelte:window onkeydown={keydown} onclick={() => (more = false)} />
<a class="skip" href="#main">Skip to the page</a>
<header class="top" class:searching class:bare>
  <div class="in">
    <a class="brand" href={bare ? '/' : view.home}>Mandate</a>
    {#if bare || id === 'door'}<span class="look"></span>{:else}<Lookup bind:this={barlook} ondone={() => (searching = false)} />{/if}
    <nav aria-label="Places">
      {#if !bare}
        {#each NAV as [nid, label, href] (nid)}<a {href} aria-current={cur(nid)}>{label}</a>{/each}
        <span class="menu" class:open={more}>
          <button aria-current={inMore ? 'page' : undefined} aria-haspopup="true" aria-expanded={more} onclick={(e) => (e.stopPropagation(), (more = !more))}>More<Icon name="down" /></button>
          <span class="pop">{#each MORE as [mid, label, href, sub] (mid)}<a {href} aria-current={cur(mid)}>{label}<small>{sub}</small></a>{/each}<button class="tbm" onclick={() => app.toggleTheme()}>{app.theme === 'night' ? 'Light theme' : 'Night theme'}</button></span>
        </span>
        <span class="sep"></span>
      {/if}
      <button class="tb" aria-label={app.theme === 'night' ? 'Use the light theme' : 'Use the night theme'} onclick={() => app.toggleTheme()}><Icon name={app.theme === 'night' ? 'sun' : 'moon'} /></button>
      {#if !bare}
        <WalletSwitch />
      {/if}
    </nav>
    <span class="pbtns">
      {#if !bare}<WalletSwitch phone />{/if}
      {#if !bare && id !== 'door'}<button aria-label="Enter a wallet or a coin" onclick={() => ((searching = true), setTimeout(() => barlook?.focus()))}><Icon name="search" /></button>{/if}
      <button class="pt" aria-label="Change theme" onclick={() => app.toggleTheme()}><Icon name={app.theme === 'night' ? 'sun' : 'moon'} /></button>
    </span>
  </div>
</header>
<main id="main" tabindex="-1" class:narrow={bare}>{@render children()}</main>
<Undo />
{#if !bare}
  <nav class="tabbar" aria-label="Places">
    {#each NAV.filter(([n]) => n !== 'record') as [nid, label, href, ic] (nid)}<a {href} aria-current={cur(nid)}><Icon name={ic} />{label === 'Your coins' ? 'Coins' : label}</a>{/each}
    <a href="/more" aria-current={['record', 'how', 'more'].includes(id) ? 'page' : undefined}><Icon name="more" />More</a>
  </nav>
{/if}

<style>
  main:focus { outline: 0; }
  /* How it works and Your data are in More: More lights while one of them is open */
  .top :global(nav .menu > button[aria-current='page']) { color: var(--ink); font-weight: 600; box-shadow: inset 0 -2px 0 var(--ink); border-radius: 0; }
  main.narrow { max-width: 860px; }
  .top.bare :global(nav) { display: flex; }
  @media (max-width: 860px) {
    .top.bare .pbtns { display: flex; }
    .top.bare :global(nav) { display: none; }
  }
</style>
