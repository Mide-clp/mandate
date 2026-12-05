<!--
  The research app's shell (layout and headers skills; decision D37 moved it here from the root layout so the platform
  pages are drawn by their own). Desk (1024 and up): sidebar, top bar, banner slot, content; hand: top bar, banner
  slot, content, the fixed kill switch bar and the tab bar. The frame is chosen with {#if desk.current} so the other
  frame's navs are never in the DOM. The top bar carries the platform's switcher (AppSwitcher, the same one Meme Desk
  and the platform pages carry) and the platform-wide bell. The command bar, the shortcut sheet and the G chords are
  this app's. The last research screen is remembered under research.last_route, so the switcher's way back lands
  where the operator was. Legacy routes render inside a main landmark here; registry screens bring their own through
  Screen.
-->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { MediaQuery } from 'svelte/reactivity';
  import { createQuery } from '@tanstack/svelte-query';
  import { PersistedState } from 'runed';
  import { keys } from '#lib/query/keys';
  import { listSettings } from '#lib/api';
  import { tape } from '#lib/events/store.svelte';
  import { theme } from '#lib/theme.svelte';
  import { shortcuts } from '#lib/nav/shortcuts.svelte';
  import { chordScreens, screenFor, sectionFor, titleFor, onScreen } from '#lib/nav/screens';
  import { mandate } from '#lib/shell/mandate.svelte';
  import { screenTitle } from '#lib/nav/title.svelte';
  import { freshness, hhmmss, ageText } from '#lib/shell/freshness.svelte';
  import { inspectorFrame } from '#lib/shell/inspector.svelte';
  import { getKill, LAST_ROUTE_KEY } from '#lib/shell/apps';
  import { jumpTo } from '#lib/nav/jump';
  import Sidebar from '#lib/shell/Sidebar.svelte';
  import TopBar from '#lib/shell/TopBar.svelte';
  import TabBar from '#lib/shell/TabBar.svelte';
  import Banner from '#lib/shell/Banner.svelte';
  import CommandBar, { type CommandAction } from '#lib/shell/CommandBar.svelte';
  import ShortcutSheet from '#lib/shell/ShortcutSheet.svelte';

  let { children } = $props();

  const desk = new MediaQuery('(width >= 1024px)');
  // The operator's own choice; absent means the default for the width: rail at 1024 to 1279, expanded from 1280.
  const sidebar = new PersistedState<'expanded' | 'rail' | null>('mandate_sidebar', null);
  let width = $state(1440);
  let commandOpen = $state(false);
  let sheetOpen = $state(false);

  // Auto-rail while a docked inspector would leave the content column under 720 (the operator's choice is kept).
  const autoRail = $derived(inspectorFrame.docked && width - 240 - 400 - 48 < 720);
  const chosen = $derived(sidebar.current ?? (width < 1280 ? 'rail' : 'expanded'));
  const rail = $derived(chosen === 'rail' || autoRail);
  const toggleSidebar = () => { sidebar.current = rail ? 'expanded' : 'rail'; };

  // The same query the root layout reads (one request): the banner says when the core is not answering.
  const settings = createQuery(() => ({ queryKey: keys.settings.all(), queryFn: listSettings, staleTime: 60_000 }));
  const kill = getKill();

  const path = $derived(page.url.pathname);
  const hit = $derived(screenFor(path));
  // The asset page keeps its summary bar in view on a phone, so the kill switch bar folds into the tab row there.
  const folded = $derived(hit?.screen.id === 'subject');
  const own = $derived(!!hit && onScreen.has(hit.screen.id));
  const title = $derived(hit && screenTitle.value ? screenTitle.value : titleFor(path));
  const section = $derived(sectionFor(path));
  const stale = $derived(freshness.stale(path));
  $effect(() => { const to = path + page.url.search; try { localStorage.setItem(LAST_ROUTE_KEY, to); } catch { /* private mode */ } });

  const banner = $derived.by(() => {
    if (mandate.state === 'paused') return { kind: 'paused' as const, text: mandate.sentence(), action: { label: 'Resume', onclick: () => document.querySelector<HTMLElement>('[data-testid="kill-switch"]')?.click() } };
    if (mandate.state === 'unknown' && settings.isError) return { kind: 'unavailable' as const, heading: 'Mandate is not answering.', text: `${(settings.error as Error).message}. Retrying every 10 s.`, action: { label: 'Retry', onclick: () => settings.refetch() } };
    if (stale && freshness.newestAt) {
      const scope = section === 'live' ? 'Activity expects an event every minute' : section === 'money' ? 'Money expects an event every 5 minutes' : 'This screen expects an event every 5 minutes';
      return { kind: 'stale' as const, text: `Stale: last event ${hhmmss(new Date(freshness.newestAt))} UTC, ${ageText(freshness.ageMs ?? 0)}. ${scope}; showing what Mandate last sent.`, action: tape.status === 'open' ? undefined : { label: 'Reconnect', onclick: () => tape.reconnect() } };
    }
    return null;
  });
  // The API down banner retries every 10 s.
  $effect(() => { if (!settings.isError) return; const t = setInterval(() => settings.refetch(), 10_000); return () => clearInterval(t); });

  const actions = $derived<CommandAction[]>([
    mandate.paused
      ? { label: 'Resume', value: 'action:resume', keywords: ['resume', 'start'], run: () => document.querySelector<HTMLElement>('[data-testid="kill-switch"]')?.click() }
      : { label: 'Stop everything', value: 'action:kill', keywords: ['stop', 'pause', 'kill'], run: () => document.querySelector<HTMLElement>('[data-testid="kill-switch"]')?.click() },
    { label: theme.resolved === 'paper' ? 'Switch to night' : 'Switch to paper', value: 'action:theme', keywords: ['theme', 'dark', 'light', 'night', 'paper'], run: () => theme.toggle() },
    { label: shortcuts.enabled ? 'Turn single-key shortcuts off' : 'Turn single-key shortcuts on', value: 'action:shortcuts', keywords: ['keys', 'shortcuts'], run: () => shortcuts.setEnabled(!shortcuts.enabled) },
  ]);

  // This app's keys. Modifier keys always on; character keys inert in fields and while a dialog is open.
  $effect(() => {
    const offs = [
      shortcuts.register({ key: 'mod+k', scope: 'global', modifier: true, run: () => (commandOpen = !commandOpen) }),
      shortcuts.register({ key: 'mod+b', scope: 'global', modifier: true, run: () => { if (desk.current) toggleSidebar(); } }),
      shortcuts.register({ key: '?', scope: 'global', run: () => (sheetOpen = true) }),
      shortcuts.register({ key: '/', scope: 'global', run: () => (commandOpen = true) }),
      ...chordScreens().map((s) => shortcuts.registerChord(s.chord!.toLowerCase(), () => goto(s.path))),
    ];
    return () => offs.forEach((f) => f());
  });
  /** Navigate from the command bar; a path with #anchor lands on that view once the page has drawn it. */
  async function go(p: string) {
    const hash = p.split('#')[1];
    try { await goto(p); } catch { location.href = p; return; }
    if (hash) await jumpTo(hash);
  }
</script>

<svelte:window bind:innerWidth={width} />
<svelte:head>
  <title>{mandate.documentTitle(title)}</title>
</svelte:head>

{#if desk.current}
  <div class="frame">
    <Sidebar {rail} current={section} screen={hit?.screen.id} needsYou={mandate.needsYou} signoff={mandate.signoff} ontoggle={toggleSidebar} />
    <div class="column">
      <TopBar {title} {stale} oncommand={() => (commandOpen = true)} onstop={kill.stop} onresume={kill.resume} />
      <Banner kind={banner?.kind ?? null} heading={banner && 'heading' in banner ? banner.heading : undefined} text={banner?.text ?? ''} action={banner?.action} />
      {#if own}{@render children()}{:else}<main class="legacy" aria-label="Content" id="content" tabindex="-1">{@render children()}</main>{/if}
    </div>
  </div>
{:else}
  <div class="hand" class:folded>
    <TopBar {title} hand oncommand={() => (commandOpen = true)} onstop={kill.stop} onresume={kill.resume} />
    <Banner kind={banner?.kind ?? null} heading={banner && 'heading' in banner ? banner.heading : undefined} text={banner?.text ?? ''} action={banner?.action} />
    {#if own}{@render children()}{:else}<main class="legacy" aria-label="Content" id="content" tabindex="-1">{@render children()}</main>{/if}
    <TabBar current={section} screen={hit?.screen.id} folded={folded} onstop={kill.stop} onresume={kill.resume} />
  </div>
{/if}
<CommandBar bind:open={commandOpen} {actions} {rail} ongo={go} onshortcuts={() => (sheetOpen = true)} ontogglesidebar={toggleSidebar} />
<ShortcutSheet bind:open={sheetOpen} />

<style>
  .frame { display: flex; align-items: flex-start; min-height: 100dvh; }
  .column { flex: 1; min-width: 0; }
  .hand { min-height: 100dvh; padding-bottom: calc(var(--layout-tabbar) + var(--layout-killbar) + env(safe-area-inset-bottom)); }
  .hand.folded { padding-bottom: calc(var(--layout-tabbar) + env(safe-area-inset-bottom)); }
  .legacy { display: block; padding: 0 var(--space-gutter) var(--space-page); outline: none; max-width: var(--layout-content-max); }
  @media (--bp-sm) { .legacy { padding: 0 var(--space-gutter-desk) var(--space-page); } }
</style>
