<!--
  PressToggle: a two-state toggle button (aria-pressed always present, true or false) with a small box that fills
  when on; used for "Show unread first" and "Pause the feed". Sentence case, 24 px target.
  Props: pressed (bindable), label, onchange.
-->
<script lang="ts">
  let { pressed = $bindable(false), label, onchange }: { pressed?: boolean; label: string; onchange?: (v: boolean) => void } = $props();
</script>

<button type="button" class="tog t-secondary" aria-pressed={pressed} onclick={() => { pressed = !pressed; onchange?.(pressed); }} data-component="PressToggle">
  <span class="box" aria-hidden="true"></span>{label}
</button>

<style>
  .tog { position: relative; display: inline-flex; align-items: center; gap: var(--size-2); min-height: 24px; padding: 0 var(--size-2) 0 var(--size-1); border: 0; border-radius: var(--radius-md); background: none; color: var(--fg); cursor: pointer; }
  .tog::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: var(--fg); opacity: 0; pointer-events: none; }
  @media (hover: hover) { .tog:hover::after { opacity: var(--layer-hover); } }
  .box { width: 12px; height: 12px; border: 1.5px solid var(--fg); border-radius: 2px; }
  .tog[aria-pressed="true"] .box { background: var(--fg); box-shadow: inset 0 0 0 2px var(--bg-app); }
</style>
