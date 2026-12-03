<!--
  AppSwitcher: the app and platform switcher (FRONTEND 3, 4.0; decisions D21 and D37), one component for every console.
  A 32 px square with the platform mark at the far left of each top bar. Its menu, on the popover ground, lists every
  app with its mark, line and state (the current one marked "you are here", the others as the way across), then the
  platform: its overview, the Notification Center with the platform-wide unread split by app, Settings, spend by app
  and keys; then the kill switch (the console opens its own two-step dialog through onkill: nothing stops from here)
  and sign out. Drawn from GET /api/platform/apps; when that does not answer the menu says so and keeps the way home.
  Keys: Enter or Space opens, the arrows move between items, Home and End jump, Escape closes and returns focus.
  Motion: the menu rises 4 px and fades in (switcher-in, 180 ms) and its rows follow 24 ms apart (switcher-row-in,
  200 ms); reduced motion: it is there at once.
  Props: apps, current (the app this console is, or null on a platform page), here (the current path, which marks a
  platform page current), launcher (the all-apps page), signedIn, onkill, onsignout.
-->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import AppMark from './AppMark.svelte';
  import { appStateWord, bellPill, NOTE_SCOPES, type PlatformApps } from './platform';

  let { apps, current = null, here = '', launcher, signedIn = true, onkill, onsignout }: {
    apps: PlatformApps | undefined; current?: string | null; here?: string; launcher?: string; signedIn?: boolean;
    onkill: () => void; onsignout?: () => void;
  } = $props();

  let open = $state(false);
  let btn: HTMLButtonElement | undefined = $state();
  let menu: HTMLDivElement | undefined = $state();

  const bell = $derived(apps?.bell);
  const split = $derived(NOTE_SCOPES.filter((s) => (bell?.by_app?.[s.id] ?? 0) > 0).map((s) => `${bell!.by_app![s.id]} ${s.name}`).join(' · '));
  const isHere = (href: string) => {
    const path = href.split(/[?#]/)[0];
    return !!here && (here === path || (path !== '/platform' && here.startsWith(`${path}/`)));
  };
  const items = () => [...(menu?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])];

  async function show() {
    open = true;
    await tick();
    items()[0]?.focus();
  }
  function close(refocus = false) {
    open = false;
    if (refocus) btn?.focus();
  }
  function onMenuKey(e: KeyboardEvent) {
    const all = items();
    const i = all.indexOf(document.activeElement as HTMLElement);
    const to = e.key === 'ArrowDown' ? (i + 1) % all.length : e.key === 'ArrowUp' ? (i - 1 + all.length) % all.length : e.key === 'Home' ? 0 : e.key === 'End' ? all.length - 1 : -1;
    if (to >= 0) { e.preventDefault(); all[to]?.focus(); }
    if (e.key === 'Tab') close();
  }
  onMount(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape' && open) { e.stopPropagation(); close(true); } };
    const onDoc = (e: MouseEvent) => { if (open && !(e.target as HTMLElement).closest('[data-component="AppSwitcher"]')) close(); };
    window.addEventListener('keydown', onKey, true);
    document.addEventListener('click', onDoc);
    return () => { window.removeEventListener('keydown', onKey, true); document.removeEventListener('click', onDoc); };
  });
  const kill = () => { close(); onkill(); };
  const signout = () => { close(true); onsignout?.(); };
</script>

<div class="switcher" data-component="AppSwitcher" data-current={current ?? 'platform'}>
  <button bind:this={btn} type="button" class="mark" aria-label="Switch app or open a platform page" aria-haspopup="menu" aria-expanded={open}
    onclick={() => (open ? close() : show())} title="Apps and platform">
    <AppMark app="platform" />
    {#if bell && bell.count > 0}<span class="dot" aria-hidden="true"></span>{/if}
  </button>
  {#if open}
    <!-- svelte-ignore a11y_interactive_supports_focus -->
    <div bind:this={menu} class="menu" role="menu" aria-label="Apps and platform" tabindex="-1" onkeydown={onMenuKey}>
      <div class="label section">Apps on the platform</div>
      {#if apps}
        {#each apps.apps as a, i (a.id)}
          {#if a.id === current}
            <div class="item current" role="menuitem" tabindex="-1" aria-current="true" data-app={a.id} style:--i={i}>
              <span class="name"><AppMark app={a.id} /><span class="nm">{a.name}</span><span class="here">you are here</span></span>
              <span class="line"><span class="state" data-state={a.state}></span>{a.line} · {appStateWord(a.state)}</span>
            </div>
          {:else}
            <a class="item" role="menuitem" tabindex="-1" href={a.href} data-app={a.id} data-switch="true" onclick={() => close()} style:--i={i}>
              <span class="name"><AppMark app={a.id} /><span class="nm">{current ? `Switch to ${a.name}` : a.name}</span><span class="arrow" aria-hidden="true">&rarr;</span></span>
              <span class="line"><span class="state" data-state={a.state}></span>{a.line} · {appStateWord(a.state)}</span>
            </a>
          {/if}
        {/each}
        {#if launcher}<a class="item small" role="menuitem" tabindex="-1" href={launcher} data-platform-link="launcher" onclick={() => close()}>All apps (the launcher)</a>{/if}
        <hr />
        <div class="label section">Platform</div>
        {@const home = apps.platform ?? { name: 'Platform', href: '/platform' }}
        <a class="item small" role="menuitem" tabindex="-1" href={home.href} data-platform-link="platform" aria-current={here === home.href ? 'page' : undefined} onclick={() => close()}>
          <span class="name"><AppMark app="platform" size={16} /><span class="nm">{home.name} overview</span></span>
        </a>
        {#each apps.services as s (s.id)}
          <a class="item small" role="menuitem" tabindex="-1" href={s.href} data-platform-link={s.id} aria-current={isHere(s.href) ? 'page' : undefined} onclick={() => close()}>
            <span class="name"><span class="nm">{s.name}</span>{#if s.id === 'alerts' && bell && bell.count > 0}<span class="pill" data-bell-count={bell.count}>{bellPill(bell.count)}</span>{/if}</span>
            {#if s.id === 'alerts' && split}<span class="line flat" data-bell-split>{split}</span>{/if}
          </a>
        {/each}
        <hr />
        <button type="button" class="item small kill" role="menuitem" tabindex="-1" data-kill="true" onclick={kill}>
          {apps.kill.stopped ? 'Resume every app' : 'Kill switch'}<span class="line flat">{apps.kill.stopped ? 'every app is stopped; resuming asks first' : 'stops every app, two steps'}</span>
        </button>
      {:else}
        <div class="item muted" role="menuitem" tabindex="-1" aria-disabled="true">The platform did not answer (GET /api/platform/apps), so the apps list is unavailable.</div>
        <a class="item small" role="menuitem" tabindex="-1" href="/platform" data-platform-link="platform" onclick={() => close()}>Open the platform overview</a>
        {#if launcher}<a class="item small" role="menuitem" tabindex="-1" href={launcher} data-platform-link="launcher" onclick={() => close()}>Open the launcher</a>{/if}
      {/if}
      {#if onsignout}
        <button type="button" class="item small" role="menuitem" tabindex="-1" data-signout="true" onclick={signout}>Sign out{#if !signedIn}<span class="line flat">not signed in on this browser</span>{/if}</button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .switcher { position: relative; flex: none; }
  .mark { position: relative; display: grid; place-items: center; width: var(--control-md); height: var(--control-md); padding: 0; border-radius: var(--radius-control, var(--radius-md)); border: 1px solid var(--btn-border); background: var(--bg-surface, var(--bg-app)); color: var(--fg); box-shadow: var(--shadow-xs); cursor: pointer; }
  @media (hover: hover) { .mark:hover { border-color: var(--border-hover); background: var(--bg-element-hover); } }
  .mark:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .mark[aria-expanded='true'] { background: var(--bg-element); border-color: var(--border-hover); box-shadow: none; }
  .dot { position: absolute; top: -3px; right: -3px; width: var(--size-2); height: var(--size-2); border-radius: var(--radius-pill); background: var(--solid-warning); box-shadow: 0 0 0 2px var(--bg-app); }
  .menu { position: absolute; left: 0; top: calc(100% + var(--size-2)); z-index: var(--z-popover); width: 320px; max-width: calc(100vw - 2 * var(--space-gutter)); max-height: calc(100dvh - var(--layout-topbar) - var(--size-4)); overflow: auto;
    padding: 6px; background: var(--bg-popover); color: var(--fg); border: 1px solid var(--border-subtle); border-radius: var(--radius-card, var(--radius-lg)); box-shadow: var(--shadow-dropdown, var(--shadow-ambient)); outline: none; }
  .section { padding: var(--size-2) 10px var(--size-1); color: var(--fg-muted); }
  .item { display: flex; flex-direction: column; gap: 2px; width: 100%; text-align: left; padding: var(--size-2) 10px; border-radius: var(--radius-control, var(--radius-md)); color: var(--fg); text-decoration: none; background: none; border: 0; font: inherit; cursor: pointer; }
  @media (hover: hover) { .item:hover { background: var(--bg-element-hover); } }
  .item:focus-visible { background: var(--bg-element-hover); outline: 2px solid var(--ring); outline-offset: -2px; }
  .item[aria-current='page'] { background: var(--bg-element); font-weight: 500; }
  .current { cursor: default; background: var(--bg-element); }
  @media (hover: hover) { .current:hover { background: var(--bg-element); } }
  .name { display: flex; align-items: center; gap: var(--size-2); font-weight: 500; }
  .small .name { font-weight: 400; }
  .nm { flex: 1; min-width: 0; }
  .here { font-size: var(--text-label); line-height: var(--text-label-lh); letter-spacing: var(--label-tracking); text-transform: var(--label-case); color: var(--fg-muted); font-weight: var(--label-weight); }
  .arrow { color: var(--fg-muted); }
  @media (hover: hover) and (prefers-reduced-motion: no-preference) { .arrow { transition: translate var(--motion-fast) var(--ease-enter); } a.item:hover .arrow { translate: 3px 0; } }
  .line { display: flex; align-items: center; gap: var(--size-1); padding-left: calc(20px + var(--size-2)); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); color: var(--fg-muted); }
  .line.flat { padding-left: 0; }
  .state { flex: none; width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--fg-muted); }
  .state[data-state='running'], .state[data-state='paper'] { background: var(--fg-success); }
  .state[data-state='live'] { background: var(--solid-danger); }
  .state[data-state='halted'], .state[data-state='stopped'] { background: var(--solid-warning); }
  .small { padding-top: 6px; padding-bottom: 6px; }
  .pill { min-width: var(--size-4); height: var(--size-4); padding: 0 5px; border-radius: var(--radius-pill); background: var(--solid-warning); color: var(--solid-warning-contrast); font-size: var(--text-micro); line-height: var(--size-4); text-align: center; font-variant-numeric: tabular-nums; font-weight: 500; }
  .muted { color: var(--fg-muted); cursor: default; }
  .kill { color: var(--fg-danger); font-weight: 500; }
  .kill .line { font-weight: 400; }
  hr { border: 0; border-top: 1px solid var(--border-subtle); margin: var(--size-2) 0; }
  @media (prefers-reduced-motion: no-preference) {
    .menu { animation: switcher-in 180ms var(--ease-enter) both; }
    .menu > .item { animation: switcher-row-in 200ms var(--ease-enter) both; animation-delay: calc(var(--i, 0) * 24ms + 40ms); }
  }
  @keyframes -global-switcher-in { from { opacity: 0; translate: 0 -4px; } to { opacity: 1; translate: 0 0; } }
  @keyframes -global-switcher-row-in { from { opacity: 0; translate: -4px 0; } to { opacity: 1; translate: 0 0; } }
</style>
