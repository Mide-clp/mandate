<!--
  Toast: the one status toast, a short line that says that something occurred.
  Mount it one time in the app shell. Any code calls toast(message, { duration }) or dismissToast() from shell/toast.svelte.
  One at a time: a new toast replaces the current one.
  The polite live region (role status, aria-live polite) is always in the DOM, so a screen reader reads each new line one time.
  The close control is outside it, so it is not read with the line.
  Place: bottom centre on desk. On a phone, it is above the tab bar of the app.
  Its bottom adds var(--tabbar-height, 0px), which the app sets on :root while its tab bar shows.
  Time: the duration from the call (default 4 s).
  The timer pauses while the toast is hovered or has focus, and then continues with the remaining time.
  Escape closes it. The close control also closes it.
  Look from tokens: bg.popover, border.subtle, radius.card, shadow.dropdown, text.secondary. 480 px wide at most.
  Motion: it fades in and rises 8 px over motion.toast (toast-in). Each new toast plays this again.
  Reduced motion: it shows at once.
  Props: closeLabel (the name of the close control, default "Close").
  Hooks: [data-component="Toast"][data-state="open|closed"], [data-toast-message].
-->
<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import Button from '../components/Button.svelte';
  import { toastState, dismissToast } from './toast.svelte.js';

  let { closeLabel = 'Close' }: { closeLabel?: string } = $props();

  const current = $derived(toastState.current);
  let card = $state<HTMLDivElement>();
  let hovered = $state(false);
  let focused = $state(false);
  const paused = $derived(hovered || focused);

  // The remaining time of the toast on screen. It is kept across pauses.
  let left = 0;
  let shownId = 0;
  let startedAt = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  $effect(() => {
    const t = current;
    if (!t) { shownId = 0; hovered = false; focused = false; return; }
    if (t.id !== shownId) {
      shownId = t.id;
      left = t.duration;
      // A toast that replaces another plays its entrance again.
      for (const a of untrack(() => card)?.getAnimations() ?? []) { a.cancel(); a.play(); }
    }
    if (paused) return;
    startedAt = Date.now();
    timer = setTimeout(() => { if (toastState.current?.id === t.id) dismissToast(); }, left);
    return () => { clearTimeout(timer); left = Math.max(0, left - (Date.now() - startedAt)); };
  });

  onMount(() => {
    const key = (e: KeyboardEvent) => { if (e.key === 'Escape' && toastState.current && !e.defaultPrevented) dismissToast(); };
    addEventListener('keydown', key);
    return () => { removeEventListener('keydown', key); clearTimeout(timer); };
  });

  function focusout(e: FocusEvent) {
    const to = e.relatedTarget as Node | null;
    if (!to || !card?.contains(to)) focused = false;
  }
</script>

<div class="toaster" data-component="Toast" data-state={current ? 'open' : 'closed'}>
  <!-- svelte-ignore a11y_no_static_element_interactions (the pointer only pauses the timer) -->
  <div bind:this={card} class="card" onpointerenter={() => (hovered = true)} onpointerleave={() => (hovered = false)}
    onfocusin={() => (focused = true)} onfocusout={focusout}>
    <p class="msg" role="status" aria-live="polite" aria-atomic="true" data-toast-message>{current?.message ?? ''}</p>
    {#if current}<Button variant="ghost" size="sm" glyph="x" iconOnly aria-label={closeLabel} onclick={dismissToast}>{closeLabel}</Button>{/if}
  </div>
</div>

<style>
  .toaster { position: fixed; z-index: var(--z-toast); left: var(--size-4); right: var(--size-4); bottom: calc(var(--tabbar-height, 0px) + var(--size-4));
    display: flex; justify-content: center; pointer-events: none; }
  @media (width >= 1024px) { .toaster { bottom: var(--size-6); } }
  .msg { margin: 0; }
  [data-state="closed"] .msg { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  [data-state="open"] .card { display: flex; align-items: center; gap: var(--size-2); max-width: min(480px, 100%); padding: var(--size-1) var(--size-1) var(--size-1) var(--size-4);
    background: var(--bg-popover); color: var(--fg); border: 1px solid var(--border-subtle); border-radius: var(--radius-card); box-shadow: var(--shadow-dropdown);
    font-size: var(--text-secondary); line-height: var(--text-secondary-lh); pointer-events: auto; }
  [data-state="open"] .msg { flex: 1; min-width: 0; padding-block: var(--size-2); }
  @media (prefers-reduced-motion: no-preference) { [data-state="open"] .card { animation: toast-in var(--motion-toast) var(--ease-enter) both; } }
  @keyframes -global-toast-in { from { opacity: 0; translate: 0 8px; } to { opacity: 1; translate: none; } }
</style>
