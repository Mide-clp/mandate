<!--
  Mandate's frame around a research screen: the same top bar as the front pages (the name, the field for a wallet or
  a coin, the four places, More, the theme, sign-in), one local bar under it (the crumb, then Research's own places;
  an admin wallet sees a second group), then the screen as it is. On a phone the places are a tab bar. The front
  pages are another build, so every link out of Research is a full page load.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { page } from '$app/state';
  import { afterNavigate } from '$app/navigation';
  import { theme } from '#lib/theme.svelte';
  import { who, shortAddress } from './me.svelte';

  let { crumb = '', children }: { crumb?: string; children: Snippet } = $props();
  who.start();

  const ICON: Record<string, string> = {
    search: '<circle cx="7" cy="7" r="4.5"/><path d="M10.5 10.5L14 14"/>',
    moon: '<path d="M13 9.5A5.5 5.5 0 016.5 3 5.5 5.5 0 1013 9.5z"/>',
    sun: '<circle cx="8" cy="8" r="3"/><path d="M8 1.5v1.5M8 13v1.5M1.5 8H3M13 8h1.5M3.4 3.4l1 1M11.6 11.6l1 1M3.4 12.6l1-1M11.6 4.4l1-1"/>',
    down: '<path d="M4 6l4 4 4-4"/>',
    list: '<path d="M3 4h10M3 8h10M3 12h10"/>',
    pulse: '<path d="M1.5 8h3l1.5-4 3 8 1.5-4h4"/>',
    book: '<path d="M3 3h4a1.5 1.5 0 011.5 1.5V13a1.5 1.5 0 00-1.5-1.5H3zM13 3H9.5A1.5 1.5 0 008 4.5"/><path d="M8 13a1.5 1.5 0 011.5-1.5H13V3"/>',
    more: '<circle cx="3.5" cy="8" r="0.6"/><circle cx="8" cy="8" r="0.6"/><circle cx="12.5" cy="8" r="0.6"/>',
    wallet: '<path d="M2.5 5h10a1 1 0 011 1v6a1 1 0 01-1 1h-9a1 1 0 01-1-1zM2.5 5V4a1 1 0 011-1h7"/><path d="M11 9h.1"/>',
  };

  /** Research's own places; the second group is for admin wallets. */
  /* Research's own places. Evidence, Wallet review, Your list and Research log join Coins and Deep dives once each can
     be read for one wallet's coins; until then only an admin wallet has them, for every coin, in the second group. */
  const PLACES: [string, string][] = [['/research', 'Coins'], ['/research/deep-dives', 'Deep dives']];
  const ADMIN: [string, string][] = [
    ['/research/admin', 'Desk'], ['/research/admin/researched', 'Researched'], ['/research/admin/deep-dives', 'Deep dives'], ['/research/admin/evidence', 'Evidence'],
    ['/research/admin/portfolio', 'Book'], ['/research/admin/watchlist', 'Lists'], ['/research/admin/live', 'Log'],
    ['/research/admin/queue', 'Queue'], ['/research/admin/money', 'Money'], ['/research/admin/controls', 'Controls'],
    ['/research/admin/lead', 'Lead'], ['/research/admin/runs', 'AI sessions'], ['/research/admin/ops', 'Status'],
    ['/research/platform/settings', 'Settings'],
  ];
  const path = $derived(page.url.pathname.replace(/\/$/, ''));
  const here = (href: string) => (href === '/research' ? path === href || path.startsWith('/research/coin') : href === '/research/deep-dives' ? path === href || path.startsWith('/research/deep-dive/') : href === '/research/admin' ? path === href : path === href || path.startsWith(href + '/')) ? 'page' : undefined;

  let more = $state(false);
  let searching = $state(false);
  let q = $state('');
  let bad = $state('');
  let field = $state<HTMLInputElement>();
  afterNavigate(() => { more = false; searching = false; });

  /** Where the field sends what was entered: a wallet's coins, a team's check-up, or the coin's note. */
  async function lookup(e: SubmitEvent) {
    e.preventDefault();
    const t = q.trim();
    bad = '';
    if (!t) return;
    if (/^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(t)) {
      let kind = '';
      try { const r = await fetch(`/api/resolve?q=${encodeURIComponent(t)}`, { credentials: 'same-origin' }); if (r.ok) kind = ((await r.json()) as { kind?: string }).kind ?? ''; } catch { /* the coin page looks it up */ }
      location.href = kind === 'wallet' ? `/wallet/${encodeURIComponent(t)}` : kind === 'squads' ? `/check/${encodeURIComponent(t)}` : `/coin/${encodeURIComponent(t)}?w=1`;
    } else if (/^\$?[A-Za-z][A-Za-z0-9]{1,9}$/.test(t)) location.href = `/coin/${encodeURIComponent(t.replace(/^\$/, '').toUpperCase())}?w=1`;
    else bad = 'Enter a wallet address, a coin address or a ticker.';
  }
  function keydown(e: KeyboardEvent) {
    if (e.key === 'Escape') { more = false; searching = false; }
    const el = document.activeElement;
    if (e.key === '/' && !(el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || (el instanceof HTMLElement && el.isContentEditable))) {
      e.preventDefault();
      if (matchMedia('(max-width: 860px)').matches) searching = true;
      setTimeout(() => field?.focus());
    }
  }
</script>

{#snippet ic(name: string)}<svg class="ic" viewBox="0 0 16 16" aria-hidden="true">{@html ICON[name]}</svg>{/snippet}

<svelte:window onkeydown={keydown} onclick={() => (more = false)} />
<div class="mframe" data-component="MandateFrame">
  <header class="top" class:searching data-component="TopBar">
    <div class="in">
      <a class="brand" href={who.home}>Mandate</a>
      <form class="look" role="search" onsubmit={lookup}>
        <label class="f">{@render ic('search')}<span class="sr-only">Wallet or coin</span><input bind:this={field} bind:value={q} placeholder="Wallet or coin" autocomplete="off" spellcheck="false" aria-describedby={bad ? 'look-bad' : undefined} /><kbd>/</kbd></label>
        {#if bad}<p class="bad" id="look-bad" role="alert">{bad}</p>{/if}
      </form>
      <nav aria-label="Places">
        <a href={who.home}>Your coins</a>
        <a href="/research" aria-current="page">Research</a>
        <a href="/activity">Activity</a>
        <a href="/record">Record</a>
        <span class="mmenu" class:open={more}>
          <button type="button" aria-haspopup="true" aria-expanded={more} onclick={(e) => (e.stopPropagation(), (more = !more))}>More{@render ic('down')}</button>
          <span class="mpop">
            <a href="/check">Squads<small>{who.wallet ? 'Your teams, their rules and fixes' : "A check-up for a team's treasury"}</small></a>
            <a href="/guide">How it works<small>From your coins to the result, step by step</small></a>
            {#if who.admin}<a href="/admin">Running Mandate<small>Queue, controls and costs, for admin wallets</small></a>{/if}
          </span>
        </span>
        <span class="sep"></span>
        <button type="button" aria-label={theme.resolved === 'night' ? 'Use the light theme' : 'Use the night theme'} onclick={() => theme.toggle()}>{@render ic(theme.resolved === 'night' ? 'sun' : 'moon')}</button>
        {#if who.wallet}<a class="signin" href="/more" title="Signed in: sign out is here"><span class="addr">{shortAddress(who.wallet)}</span></a>
        {:else}<a class="signin" href="/?signin=1">Sign in</a>{/if}
      </nav>
      <span class="pbtns">
        <button type="button" aria-label="Enter a wallet or a coin" onclick={() => ((searching = true), setTimeout(() => field?.focus()))}>{@render ic('search')}</button>
        <button type="button" aria-label="Change theme" onclick={() => theme.toggle()}>{@render ic(theme.resolved === 'night' ? 'sun' : 'moon')}</button>
      </span>
    </div>
  </header>
  <div class="local" data-jump-clear>
    <div class="in">
      <p class="crumb"><a href="/research">Research</a>{#if crumb}<span class="sl" aria-hidden="true">/</span><span>{crumb}</span>{/if}</p>
      <nav aria-label="Research">
        {#each PLACES as [href, label] (href)}<a {href} aria-current={here(href)}>{label}</a>{/each}
        {#if who.wallet}<a href="/?tab=list" data-sveltekit-reload>Your list</a>{/if}
        {#if who.admin}<span class="sep"></span>{#each ADMIN as [href, label] (href)}<a {href} aria-current={here(href)}>{label}</a>{/each}{/if}
      </nav>
    </div>
  </div>
  <div class="body">{@render children()}</div>
  <nav class="tabbar" aria-label="Places">
    <a href={who.home}>{@render ic('wallet')}Coins</a>
    <a href="/research" aria-current="page">{@render ic('book')}Research</a>
    <a href="/activity">{@render ic('pulse')}Activity</a>
    <a href="/record">{@render ic('list')}Record</a>
    <a href="/more">{@render ic('more')}More</a>
  </nav>
</div>

<style>
  .mframe {
    --m-paper: var(--bg-app); --m-sheet: var(--bg-popover); --m-sunk: var(--bg-subtle); --m-ink: var(--fg); --m-ink-2: var(--fg-muted);
    --m-rule: var(--border-subtle); --m-rule-2: var(--border); --m-wash: var(--color-accent-3); --m-serif: 'Literata', Georgia, serif;
    --m-bar: 60px; --m-max: 1320px; --m-gut: 32px;
    min-height: 100dvh; font-family: var(--font-sans);
  }
  .ic { width: 16px; height: 16px; flex: none; stroke: currentColor; fill: none; stroke-width: 1.6; stroke-linecap: round; stroke-linejoin: round; }
  .top { position: sticky; top: 0; z-index: 30; height: var(--m-bar); background: var(--m-paper); border-bottom: 1px solid var(--m-ink); font-size: 15px; line-height: 1.5; }
  .top .in, .local .in { max-width: var(--m-max); margin: 0 auto; height: 100%; padding: 0 var(--m-gut); display: flex; align-items: center; gap: 24px; }
  .brand { align-self: stretch; display: inline-flex; align-items: center; text-decoration: none; color: var(--m-ink); font: 600 21px/1 var(--m-serif); letter-spacing: -0.01em; }
  .look { position: relative; flex: 1; max-width: 360px; margin: 0 0 0 8px; }
  .look .f { display: flex; align-items: center; gap: 8px; height: 38px; padding: 0 12px; background: var(--m-sheet); border: 1px solid var(--m-rule-2); border-radius: 6px; }
  .look .f:focus-within { border-color: var(--m-ink); box-shadow: 0 0 0 3px var(--m-wash); }
  .look input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: var(--m-ink); font: inherit; }
  .look input::placeholder { color: var(--m-ink-2); }
  .look kbd { font: 500 11px var(--font-sans); color: var(--m-ink-2); border: 1px solid var(--m-rule-2); border-radius: 4px; padding: 1px 5px; }
  .look .bad { position: absolute; left: 0; top: calc(100% + 6px); margin: 0; padding: 8px 12px; background: var(--m-sheet); border: 1px solid var(--m-ink); border-radius: 6px; font-size: 14px; white-space: nowrap; z-index: 2; }
  .top nav { margin-left: auto; display: flex; align-items: center; gap: 4px; }
  .top nav a, .top nav button { height: 36px; padding: 0 12px; display: inline-flex; align-items: center; gap: 6px; border: 0; background: none; border-radius: 6px; color: var(--m-ink-2); text-decoration: none; font: inherit; font-weight: 500; cursor: pointer; }
  .top nav a:hover, .top nav button:hover { background: var(--m-sunk); color: var(--m-ink); }
  .top nav a[aria-current='page'] { color: var(--m-ink); font-weight: 600; box-shadow: inset 0 -2px 0 var(--m-ink); border-radius: 0; }
  .top nav .sep { width: 1px; height: 20px; background: var(--m-rule-2); margin: 0 8px; }
  .top nav .signin { border: 1px solid var(--m-ink); color: var(--m-ink); font-weight: 600; }
  .addr { font-family: var(--font-mono); font-size: 0.86em; }
  .mmenu { position: relative; }
  .mmenu .mpop { position: absolute; right: 0; top: 42px; min-width: 250px; background: var(--m-sheet); border: 1px solid var(--m-ink); border-radius: 10px; box-shadow: 0 1px 2px rgb(20 24 20 / 0.06), 0 8px 24px rgb(20 24 20 / 0.08); padding: 6px; display: none; }
  .mmenu.open .mpop { display: block; }
  .mmenu .mpop a { display: block; height: auto; padding: 9px 12px; color: var(--m-ink); }
  .mmenu .mpop a small { display: block; color: var(--m-ink-2); font-weight: 400; font-size: 13px; }
  .pbtns { display: none; }

  .local { height: 46px; border-bottom: 1px solid var(--m-rule); background: var(--m-paper); font-size: 14px; }
  .local .in { gap: 16px; }
  .crumb { margin: 0; font: 600 12px/1 var(--font-sans); letter-spacing: 0.08em; text-transform: uppercase; color: var(--m-ink-2); white-space: nowrap; }
  .crumb a { color: inherit; text-decoration: none; }
  .crumb span:last-child { color: var(--m-ink); }
  .crumb .sl { margin: 0 8px; }
  .local nav { margin-left: auto; display: flex; align-items: center; gap: 18px; min-width: 0; overflow-x: auto; scrollbar-width: none; white-space: nowrap; }
  .local nav a { color: var(--m-ink-2); text-decoration: none; padding: 13px 0; }
  .local nav a:hover { color: var(--m-ink); }
  .local nav a[aria-current='page'] { color: var(--m-ink); font-weight: 600; text-decoration: underline; text-underline-offset: 6px; text-decoration-thickness: 2px; }
  .local nav .sep { width: 1px; height: 18px; background: var(--m-rule-2); flex: none; }

  .body { max-width: var(--m-max); margin: 0 auto; }
  .tabbar { display: none; }
  @media (max-width: 1180px) { .look { max-width: 220px; } .top nav a, .top nav button { padding: 0 9px; } }
  @media (max-width: 860px) {
    .mframe { --m-gut: 16px; padding-bottom: calc(60px + env(safe-area-inset-bottom)); }
    .look, .top nav { display: none; }
    .top .in { justify-content: space-between; }
    .pbtns { display: flex; gap: 4px; }
    .pbtns button { width: 40px; height: 40px; display: grid; place-items: center; border: 0; background: none; color: var(--m-ink); border-radius: 6px; cursor: pointer; }
    .pbtns .ic, .tabbar .ic { width: 20px; height: 20px; }
    .top.searching .brand, .top.searching .pbtns { display: none; }
    .top.searching .look { display: block; max-width: none; margin: 0; }
    .local .in { gap: 12px; }
    .tabbar { position: fixed; left: 0; right: 0; bottom: 0; z-index: 30; height: 60px; display: grid; grid-template-columns: repeat(5, 1fr); background: var(--m-paper); border-top: 1px solid var(--m-ink); padding-bottom: env(safe-area-inset-bottom); }
    .tabbar a { display: grid; place-items: center; align-content: center; gap: 3px; color: var(--m-ink-2); text-decoration: none; font: 500 11.5px var(--font-sans); }
    .tabbar a[aria-current='page'] { color: var(--m-ink); font-weight: 700; box-shadow: inset 0 2px 0 var(--m-ink); }
  }
</style>
