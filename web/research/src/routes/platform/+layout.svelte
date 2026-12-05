<!--
  The platform layout (decision D37, docs/plan/platform-shell.md): the neutral frame of the pages every app shares.
  Not the research shell and not Meme Desk's: no app's sidebar, tabs or command bar. One 48 px bar on the page ground
  with one hairline under it: the switcher (the same AppSwitcher both apps carry, no app marked current), the
  platform's mark and name, its four pages as a nav with the platform's 2 px ink rule under the current one, then the
  platform-wide bell and the kill switch, which stops every app. Under 1024 the pages move to their own strip under
  the bar, which scrolls sideways inside itself. While the kill switch is on, the banner says every app is stopped.
  Wording is the platform's: every app, never "Mandate" or "the desk".
  It must not import the research shell (Sidebar, TopBar, TabBar, CommandBar), the research screen registry or
  anything under (research)/; `npm run check:platform` fails if it does.
-->
<script lang="ts">
  import { page } from '$app/state';
  import { MediaQuery } from 'svelte/reactivity';
  import AppSwitcher from '@platform/ui/shell/AppSwitcher.svelte';
  import PlatformBell from '@platform/ui/shell/PlatformBell.svelte';
  import Glyph, { type GlyphName } from '#lib/components/Glyph.svelte';
  import { screenTitle } from '#lib/nav/title.svelte';
  import { mandate } from '#lib/shell/mandate.svelte';
  import { getKill, openKill, usePlatformApps, LAST_ROUTE_KEY } from '#lib/shell/apps';
  import KillSwitch from '#lib/shell/KillSwitch.svelte';
  import SessionMark from '#lib/shell/SessionMark.svelte';
  import Banner from '#lib/shell/Banner.svelte';
  import { usePlatformNoteCount } from '#lib/screens/notifications/query';
  import { session } from '#lib/api/session.svelte';
  import { PLATFORM_NAV } from '#lib/platform/nav';

  let { children } = $props();
  const desk = new MediaQuery('(width >= 1024px)', true);
  const kill = getKill();
  const apps = usePlatformApps();
  const count = usePlatformNoteCount();
  const bell = $derived(count.data ? { count: count.data.unread, by_app: count.data.by_app } : apps.data?.bell);
  // The way back to the research app lands on its last screen (research.last_route), as Meme Desk's does on its own.
  const back = (() => { try { const r = localStorage.getItem(LAST_ROUTE_KEY); return r && r.startsWith('/') && !r.startsWith('/research/platform') ? r : null; } catch { return null; } })();
  const contract = $derived(apps.data ? { ...apps.data, bell: bell ?? apps.data.bell, apps: apps.data.apps.map((a) => (a.id === 'research' && back ? { ...a, href: back } : a)) } : undefined);
  const path = $derived(page.url.pathname.replace(/\/$/, '') || '/');
  const current = $derived(PLATFORM_NAV.find((n) => (n.href === '/research/platform' ? path === '/research/platform' : path === n.href || path.startsWith(`${n.href}/`))));
  const title = $derived(screenTitle.value || current?.label || 'Platform');
  const stopped = $derived(mandate.state === 'paused');
  const glyphs: Record<string, GlyphName> = { overview: 'house', notifications: 'bell', settings: 'sliders-horizontal', spend: 'coins' };
  const signout = () => { session.signOut().catch(() => undefined); };
  // The frame's own scroll padding (base.css): no research tab bar to clear on a phone.
  $effect(() => { document.documentElement.dataset.frame = 'platform'; return () => { delete document.documentElement.dataset.frame; }; });
</script>

<svelte:head>
  <title>{title} · Platform{bell?.count ? ` (${bell.count})` : ''}{stopped ? ' · Stopped' : ''}</title>
</svelte:head>

<div class="platform" data-layout="platform">
  <header class="bar" data-component="PlatformBar">
    <AppSwitcher apps={contract} current={null} here={path} signedIn={session.signedIn} onkill={openKill} onsignout={signout} />
    <a class="wordmark" href="/research/platform" aria-label="Platform overview"><span class="name">Platform</span><span class="sub">every app</span></a>
    {#if desk.current}
      <nav class="nav" aria-label="Platform pages">
        {#each PLATFORM_NAV as n (n.id)}
          <a href={n.href} aria-current={current?.id === n.id ? 'page' : undefined} data-platform-nav={n.id}><Glyph name={glyphs[n.id]} size={16} /><span>{n.label}</span>{#if n.id === 'notifications' && bell?.count}<span class="kn" aria-hidden="true">{bell.count > 9 ? '9+' : bell.count}</span>{/if}</a>
        {/each}
      </nav>
    {/if}
    <span class="right">
      <SessionMark hand={!desk.current} />
      <PlatformBell {bell} top={count.data?.top} size={desk.current ? 'md' : 'touch'} current={current?.id === 'notifications'} />
      <KillSwitch onstop={kill.stop} onresume={kill.resume} sentence={false} />
    </span>
  </header>
  {#if !desk.current}
    <nav class="strip" aria-label="Platform pages">
      {#each PLATFORM_NAV as n (n.id)}
        <a href={n.href} aria-current={current?.id === n.id ? 'page' : undefined} data-platform-nav={n.id}>{n.short ?? n.label}{#if n.id === 'notifications' && bell?.count}<span class="kn" aria-hidden="true">{bell.count > 9 ? '9+' : bell.count}</span>{/if}</a>
      {/each}
    </nav>
  {/if}
  <Banner kind={stopped ? 'paused' : null} heading={stopped ? 'Every app is stopped.' : undefined} text={stopped ? 'The kill switch is on: no research job runs and Meme Desk takes no new entries until you resume.' : ''}
    action={stopped ? { label: 'Resume', onclick: () => openKill() } : undefined} />
  <div class="content">{@render children()}</div>
</div>

<style>
  .platform { min-height: 100dvh; background: var(--bg-app); }
  .bar { position: sticky; top: 0; z-index: var(--z-bar); display: flex; align-items: center; gap: var(--size-3); height: var(--layout-topbar); padding: 0 var(--space-gutter); background: var(--bg-app); border-bottom: 1px solid var(--border-subtle); }
  @media (--bp-sm) { .bar { padding: 0 var(--space-gutter-desk); gap: var(--size-4); } }
  .wordmark { display: inline-flex; align-items: center; gap: var(--size-2); flex: none; min-height: var(--size-6); color: var(--fg); text-decoration: none; white-space: nowrap; font-weight: 500; }
  .wordmark:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: var(--radius-sm); }
  .sub { font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--tracking-label); text-transform: uppercase; color: var(--fg-muted); font-weight: 400; padding-left: var(--size-2); border-left: 1px solid var(--border-subtle); }
  @media (width < 420px) { .sub { display: none; } }
  .nav { display: flex; align-items: stretch; height: 100%; margin-left: var(--size-2); }
  .nav a, .strip a { position: relative; display: inline-flex; align-items: center; gap: 6px; padding: 0 var(--size-2); color: var(--fg-muted); text-decoration: none; white-space: nowrap; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  @media (hover: hover) { .nav a:hover, .strip a:hover { color: var(--fg); } }
  .nav a:focus-visible, .strip a:focus-visible { outline: 2px solid var(--ring); outline-offset: -2px; }
  .nav a::after, .strip a::after { content: ""; position: absolute; left: var(--size-2); right: var(--size-2); bottom: -1px; height: 2px; background: var(--fg); scale: 0 1; transform-origin: left; }
  .nav a[aria-current='page'], .strip a[aria-current='page'] { color: var(--fg); font-weight: 500; }
  .nav a[aria-current='page']::after, .strip a[aria-current='page']::after { scale: 1 1; }
  @media (prefers-reduced-motion: no-preference) { .nav a::after, .strip a::after { transition: scale var(--motion-fast) var(--ease-enter); } }
  .kn { min-width: var(--size-4); height: var(--size-4); padding: 0 5px; border-radius: var(--radius-pill); background: var(--bg-element); color: var(--fg); font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--size-4); text-align: center; }
  .right { margin-left: auto; display: flex; align-items: center; gap: var(--size-1); min-width: 0; }
  @media (--bp-sm) { .right { gap: var(--size-3); } }
  .strip { display: flex; height: var(--row-touch); padding: 0 var(--size-2); overflow-x: auto; scrollbar-width: none; background: var(--bg-app); border-bottom: 1px solid var(--border-subtle); }
  .strip a { min-height: var(--row-touch); }
  .content { min-width: 0; }
</style>
