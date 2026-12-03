<!--
  Kbd: one key cap or a chord. "mod+k" prints as the platform modifier, "g h" prints two caps joined by "then".
  A quiet sans keycap (BoardUI kbd): 12/16 medium on a filled pill (kbd.bg, kbd.fg), no border. Props: keys, muted
  (inside a tooltip: the cap takes the tooltip's own colours). Used where showing keys is the job (the command bar, the
  shortcut sheet) and in tooltips only when an app turns keys on (ui.showKeys).
-->
<script lang="ts">
  import { keyParts } from '../context/kbd';
  let { keys, muted = false }: { keys: string; muted?: boolean } = $props();
  const parts = $derived(keyParts(keys));
</script>

<span class="kbd-set" data-component="Kbd" class:muted>
  {#each parts as p, i (i)}
    {#if i > 0}<span class="then t-caption">then</span>{/if}
    <kbd class="kbd">{p}</kbd>
  {/each}
</span>

<style>
  .kbd-set { display: inline-flex; align-items: center; gap: var(--size-1); white-space: nowrap; }
  .kbd { display: inline-flex; align-items: center; justify-content: center; min-width: 20px; height: 20px; padding: 0 6px; border: 0; border-radius: var(--radius-pill); background: var(--kbd-bg); color: var(--kbd-fg); font-family: var(--font-ui); font-size: var(--text-label); line-height: var(--text-label-lh); font-weight: 500; letter-spacing: 0; }
  .then { color: var(--fg-muted); }
  .muted .kbd { background: var(--bg-element); color: var(--tooltip-fg-muted); }
  .muted .then { color: var(--tooltip-fg-muted); }
</style>
