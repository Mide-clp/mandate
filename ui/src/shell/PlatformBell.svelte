<!--
  PlatformBell: every app's bell (decision D37). One Notification Center serves the whole platform, so the bell is a
  link to it (/platform/notifications, or the href passed) carrying the platform-wide unread count: what needs you
  or is worth knowing in every app, never FYI. The pill shows the count (9+ past nine) in the colour of the most
  severe unread item when the console knows it (needs you danger, else warning); its accessible name and tooltip
  say the split by app ("3 unread: 2 Research, 1 Meme Desk").
  Motion: when the count changes after the first paint the numeral ticks into place (bell-tick, 240 ms) and, when it
  rose, the bell swings once (bell-ring, 600 ms). Reduced motion: neither moves.
  Props: bell (the switcher contract's), href, top (needs_you | worth_knowing | null), size (32 on a desk bar, 44 on
  a phone bar), current (true on the Notification Center itself).
-->
<script lang="ts">
  import Glyph from '../components/Glyph.svelte';
  import { bellWords, bellPill, PLATFORM_PAGES, type PlatformBell } from './platform';

  let { bell, href = PLATFORM_PAGES.notifications, top = null, size = 'md', current = false }: {
    bell: PlatformBell | undefined; href?: string; top?: string | null; size?: 'md' | 'touch'; current?: boolean;
  } = $props();

  const n = $derived(bell?.count ?? 0);
  const label = $derived(bellWords(bell));
  let tick = $state(0);
  let rang = $state(0);
  let prev: number | undefined;
  $effect(() => {
    const now = bell?.count;
    if (now !== undefined && prev !== undefined && now !== prev) { tick++; if (now > prev) rang++; }
    if (now !== undefined) prev = now;
  });
</script>

<a class="bell" class:touch={size === 'touch'} class:on={n > 0} {href} data-component="PlatformBell" data-platform-link="alerts" data-top={top ?? undefined}
  data-unread={bell ? n : undefined} aria-label={label} title={label} aria-current={current ? 'page' : undefined}>
  {#key rang}<span class="glyph" class:ring={rang > 0}><Glyph name="bell" size={size === 'touch' ? 20 : 16} /></span>{/key}
  {#if n > 0}<span class="pill" aria-hidden="true" data-bell-count={n}>{#key tick}<span class="num" class:tick={tick > 0}>{bellPill(n)}</span>{/key}</span>{/if}
</a>

<style>
  .bell { position: relative; display: inline-grid; place-items: center; width: var(--control-md); height: var(--control-md); flex: none; border-radius: var(--radius-control, var(--radius-md)); color: var(--fg-muted); text-decoration: none; }
  .bell.touch { width: var(--row-touch, 44px); height: var(--row-touch, 44px); }
  .bell.on, .bell[aria-current='page'] { color: var(--fg); }
  .bell[aria-current='page'] { background: var(--bg-element); }
  @media (hover: hover) { .bell:hover { color: var(--fg); background: var(--bg-element-hover); } }
  .bell:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .glyph { display: inline-grid; place-items: center; transform-origin: 50% 10%; }
  .pill { position: absolute; top: 0; right: -2px; display: inline-grid; place-items: center; min-width: var(--size-4); height: var(--size-4); padding: 0 5px; overflow: hidden;
    border-radius: var(--radius-pill); background: var(--solid-warning); color: var(--solid-warning-contrast); font-size: var(--text-micro); line-height: var(--size-4); font-weight: 500; font-variant-numeric: tabular-nums; box-shadow: 0 0 0 2px var(--bg-app); }
  .touch .pill { top: var(--size-1); right: var(--size-1); }
  .bell[data-top='needs_you'] .pill { background: var(--solid-danger); color: var(--solid-danger-contrast); }
  .num { display: block; }
  @media (prefers-reduced-motion: no-preference) {
    .num.tick { animation: bell-tick 240ms var(--ease-enter) both; }
    .glyph.ring { animation: bell-ring 600ms var(--ease-in-place, ease-in-out) both; }
  }
  @keyframes -global-bell-tick { from { opacity: 0; translate: 0 60%; } to { opacity: 1; translate: 0 0; } }
  @keyframes -global-bell-ring { 0%, 100% { rotate: 0deg; } 15% { rotate: 14deg; } 35% { rotate: -11deg; } 55% { rotate: 7deg; } 75% { rotate: -3deg; } }
</style>
