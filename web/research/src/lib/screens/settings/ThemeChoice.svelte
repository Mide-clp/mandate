<!--
  ThemeChoice: Paper, Night or Follow system (rung 0, applies at once) with the 600 ms day to night token cross-fade
  (component-editorial-signatures): the swap runs inside a view transition whose old and new snapshots cross-fade
  over 600 ms on the compositor, so every token changes together and nothing transitions colour in CSS. Only the
  operator's own toggle fades; first paint, the OS changing scheme and reduced motion swap at once. A second toggle
  during a fade skips the running one.
-->
<script lang="ts">
  import { theme, type Choice } from '#lib/theme.svelte';
  import { motion } from '#lib/motion.svelte';
  import Segmented from './controls/Segmented.svelte';
  let running: { skipTransition: () => void } | null = null;
  const id = $props.id();
  function choose(c: Choice) {
    type VT = { ready: Promise<void>; finished: Promise<void>; skipTransition: () => void };
    const start = (document as unknown as { startViewTransition?: (cb: () => void) => VT }).startViewTransition?.bind(document);
    running?.skipTransition();
    if (!start || motion.reduced) { theme.set(c); return; }
    const vt = start(() => { theme.set(c); document.documentElement.dataset.theme = c === 'system' ? theme.system : c; });
    running = vt;
    vt.ready.then(() => {
      const o = { duration: 600, easing: 'cubic-bezier(.4, 0, .2, 1)', fill: 'both' as const };
      document.documentElement.animate({ opacity: [1, 0] }, { ...o, pseudoElement: '::view-transition-old(root)' });
      document.documentElement.animate({ opacity: [0, 1] }, { ...o, pseudoElement: '::view-transition-new(root)' });
    }).catch(() => undefined);
    vt.finished.finally(() => { if (running === vt) running = null; });
  }
</script>

<div class="theme" data-component="ThemeChoice">
  <span class="t-body lab" id={`${id}-l`}>Theme</span>
  <Segmented label="Theme" value={theme.choice} options={[{ value: 'paper', label: 'Paper' }, { value: 'night', label: 'Night' }, { value: 'system', label: 'Follow system' }]} onchange={(v) => choose(v as Choice)} describedby={`${id}-d`} />
  <p class="t-secondary muted" id={`${id}-d`}>{theme.choice === 'system' ? `Following your device, now ${theme.system === 'night' ? 'Night' : 'Paper'}.` : 'Saved in this browser.'}</p>
</div>

<style>
  .theme { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: var(--size-1) var(--size-3); }
  .muted { grid-column: 1 / -1; margin: 0; color: var(--fg-muted); }
</style>
