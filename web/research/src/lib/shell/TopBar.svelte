<!--
  TopBar (layout and headers skills): 48 tall, sticky, paper with one hairline below. Desk, left to right: the platform's
  app switcher (AppSwitcher from @platform/ui/shell, the one Meme Desk and the platform pages carry; decision D37), the
  command bar trigger drawn as a boxed field (the title moved to the Masthead, 11 Oct 2026), then right-aligned the
  freshness line, the SSE dot with its word, the guide link (a ? glyph: what does this mean?), the sign-in lock (SessionMark), the
  platform's bell (PlatformBell: a link to the one Notification Center with every app's unread, split by app; D37), the
  pause controls (ControlsMark: a warning pill while anything is paused), and the kill switch sentence with its control.
  Hand: the switcher, then the guide link, the sign-in lock, the notifications bell, the pause pill (only while something is paused or an AI service's cap holds your jobs), an icon-only search trigger, the SSE state. Nothing else lives here.
  Props: title, hand, stale (slot 3 renders empty when the stale banner shows), oncommand, onstop, onresume.
-->
<script lang="ts">
  import Glyph from '#lib/components/Glyph.svelte';
  import Kbd from '#lib/components/Kbd.svelte';
  import Button from '#lib/components/Button.svelte';
  import Tip from '#lib/components/tips/Tip.svelte';
  import { tape } from '#lib/events/store.svelte';
  import { freshness } from './freshness.svelte';
  import KillSwitch from './KillSwitch.svelte';
  import SessionMark from './SessionMark.svelte';
  import ControlsMark from './ControlsMark.svelte';
  // Deep paths, not the shell barrel: the barrel carries platform/ui's own SignInDialog, whose global .signin rules
  // would land on this console's dialog.
  import AppSwitcher from '@platform/ui/shell/AppSwitcher.svelte';
  import PlatformBell from '@platform/ui/shell/PlatformBell.svelte';
  import { page } from '$app/state';
  import { usePlatformApps, openKill } from './apps';
  import { usePlatformNoteCount } from '#lib/screens/notifications/query';
  import { session } from '#lib/api/session.svelte';
  import { mandate } from './mandate.svelte';
  import type { StageKey } from '#lib/screens/controls/api';
  let { title, hand = false, stale = false, oncommand, onstop, onresume }:
    { title: string; hand?: boolean; stale?: boolean; oncommand: () => void; onstop: () => Promise<unknown>; onresume: () => Promise<unknown> } = $props();
  const apps = usePlatformApps();
  const count = usePlatformNoteCount();
  // The bell and the switcher read the platform-wide count (every app, split by app); the switcher's list of apps
  // and links comes from the platform.
  const bell = $derived(count.data ? { count: count.data.unread, by_app: count.data.by_app } : apps.data?.bell);
  const contract = $derived(apps.data && bell ? { ...apps.data, bell } : apps.data);
  const signout = () => { session.signOut().catch(() => undefined); };
  const sse = $derived(tape.status === 'open' ? 'Connected' : tape.status === 'connecting' ? 'Reconnecting' : 'Offline');
</script>

<header class="topbar" class:hand data-component="TopBar">
  <!-- The screen's name lives in the Masthead (the page h1); the bar keeps it only for screen readers. -->
  <span class="sr-only">{title}</span>
  <AppSwitcher apps={contract} current="research" here={page.url.pathname} signedIn={session.signedIn} onkill={openKill} onsignout={signout} />
  {#if hand}
    <span class="right">
      <a class="help" href="/research/guide" aria-label="Guide: what does this mean?" data-guide-link><Glyph name="circle-help" size={20} /></a>
      <SessionMark hand />
      <PlatformBell {bell} top={count.data?.top} size="touch" />
      {#if mandate.pausedStages.length || mandate.serviceWait}<ControlsMark hand paused={mandate.pausedStages as StageKey[]} waiting={mandate.serviceWait} />{/if}
      <Button size="lg" glyph="search" iconOnly aria-label="Open the command bar" aria-haspopup="dialog" onclick={oncommand}>Search</Button>
      <span class="sse t-caption" role="status" aria-live="polite" data-mask data-state={sse.toLowerCase()}><span class="dot" aria-hidden="true"></span>{sse}</span>
    </span>
  {:else}
    <Tip text="Open the command bar" kbd="mod+k">
      {#snippet trigger(tp)}
        <button {...tp} type="button" class="trigger t-secondary" aria-haspopup="dialog" data-shortcut="mod+k" onclick={oncommand}>
          <Glyph name="search" /><span class="ph">Search or jump to</span><Kbd keys="mod+k" />
        </button>
      {/snippet}
    </Tip>
    <span class="right">
      <!-- Freshness rides the connection word's tooltip; the mandate state lives in the Masthead dateline. -->
      <Tip text={stale ? sse : freshness.line()}>
        {#snippet trigger(tp)}<button {...tp} type="button" class="sse t-caption" data-mask data-state={sse.toLowerCase()}><span class="dot" aria-hidden="true"></span><span role="status" aria-live="polite">{sse}</span></button>{/snippet}
      </Tip>
      <Tip text="What does this mean? Open the guide" kbd="g g">
        {#snippet trigger(tp)}<a {...tp} class="help" href="/research/guide" aria-label="Guide: what does this mean?" data-guide-link><Glyph name="circle-help" size={20} /></a>{/snippet}
      </Tip>
      <SessionMark />
      <PlatformBell {bell} top={count.data?.top} />
      <ControlsMark paused={mandate.pausedStages as StageKey[]} waiting={mandate.serviceWait} />
      <KillSwitch {onstop} {onresume} sentence={false} />
    </span>
  {/if}
</header>

<style>
  .topbar { position: sticky; top: 0; z-index: var(--z-bar); display: flex; align-items: center; gap: var(--size-4); height: var(--layout-topbar); padding: 0 var(--space-gutter-desk); background: var(--bg-app); border-bottom: 1px solid var(--border-subtle); }
  .topbar.hand { padding: 0 var(--space-gutter); justify-content: space-between; }
  .title { max-width: 480px; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 0 1 auto; outline: none; }
  .trigger { position: relative; display: inline-flex; align-items: center; gap: var(--size-2); width: 280px; height: var(--size-8); padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg-muted); cursor: pointer; flex: none; }
  @media (hover: hover) { .trigger:hover { border-color: var(--border-hover); } }
  .ph { flex: 1; text-align: left; }
  .right { margin-left: auto; display: flex; align-items: center; gap: var(--size-4); min-width: 0; }
  .fresh { color: var(--fg-muted); white-space: nowrap; }
  button.sse { padding: 0; cursor: default; min-height: 24px; } /* WCAG 2.5.8: a 24 px target, whatever scrolls under the sticky bar */
  .help { display: grid; place-items: center; width: var(--size-8); height: var(--size-8); border-radius: var(--radius-pill); color: var(--fg-muted); cursor: pointer; }
  .hand .help { width: var(--row-touch); height: var(--row-touch); }
  @media (hover: hover) { .help:hover { color: var(--fg); background: var(--bg-element-hover); } }
  .help:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .sse { display: inline-flex; align-items: center; gap: var(--size-1); color: var(--fg-muted); white-space: nowrap; }
  .dot { width: var(--size-2); height: var(--size-2); border-radius: var(--radius-pill); background: var(--solid-danger); }
  .sse[data-state="connected"] .dot { background: var(--fg-success); }
  .sse[data-state="reconnecting"] .dot { background: var(--solid-warning); animation: dot-pulse var(--motion-loop) ease-in-out infinite alternate; }
  .sse:hover .dot { animation-play-state: paused; }
  @media (prefers-reduced-motion: reduce) { .sse[data-state="reconnecting"] .dot { animation: none; } }
</style>
