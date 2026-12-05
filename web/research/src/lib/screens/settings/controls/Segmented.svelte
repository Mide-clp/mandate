<!--
  Segmented: a single-choice control of two to four segments (component-segmented-control). role="group" with
  aria-pressed buttons, one tab stop on the selected segment, arrows move with wrap, Home and End jump, Space or Enter
  selects (manual activation). The selected segment shows a leading check and the 12 percent layer; the selected
  surface moves at once (no sliding indicator). Rung 0: choosing applies at once through onchange.
  Props: options ({ value, label, unavailable? }[]), value (bindable), label (the group's accessible name), size
  (sm in blocks, md at page level), onchange, describedby.
-->
<script lang="ts" generics="V extends string">
  import Glyph from '#lib/components/Glyph.svelte';
  let { options, value = $bindable(), label, size = 'sm', onchange, describedby }: {
    options: { value: V; label: string; unavailable?: string }[]; value: V; label: string; size?: 'sm' | 'md'; onchange?: (v: V) => void; describedby?: string;
  } = $props();
  let focusIdx = $state<number | null>(null);
  const els: HTMLButtonElement[] = [];
  function choose(v: V) { if (v === value) return; value = v; onchange?.(v); }
  function key(e: KeyboardEvent, i: number) {
    const n = options.length;
    const to = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? (i + 1) % n : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? (i - 1 + n) % n : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1;
    if (to < 0) return;
    e.preventDefault();
    focusIdx = to;
    els[to]?.focus();
  }
  const tabbable = (i: number) => (focusIdx ?? options.findIndex((o) => o.value === value)) === i || (options.findIndex((o) => o.value === value) < 0 && i === 0);
</script>

<div class="seg-track" data-size={size} role="group" aria-label={label} aria-describedby={describedby} data-component="Segmented">
  {#each options as o, i (o.value)}
    <button bind:this={els[i]} type="button" class="seg" data-value={o.value} aria-pressed={o.value === value} tabindex={tabbable(i) ? 0 : -1}
      aria-disabled={o.unavailable ? 'true' : undefined}
      onclick={() => { if (!o.unavailable) choose(o.value); }} onkeydown={(e) => key(e, i)} onblur={() => (focusIdx = null)}>
      {#if o.value === value}<Glyph name="check" />{/if}<span class="text">{o.label}</span>
    </button>
  {/each}
</div>

<style>
  .seg-track { display: inline-flex; gap: 2px; padding: 2px; border-radius: var(--radius-md); background: var(--bg-subtle); max-width: 100%; }
  .seg { position: relative; display: inline-flex; align-items: center; gap: 6px; height: var(--size-6); padding: 0 var(--size-2) 0 calc(var(--size-2) + 22px); border: 0; border-radius: calc(var(--radius-md) - 2px); background: none; color: var(--fg-muted); font: inherit; font-size: var(--text-label); line-height: var(--text-label-lh); font-weight: 500; white-space: nowrap; cursor: pointer; }
  .seg[aria-pressed="true"] { padding-left: var(--size-2); color: var(--fg); background: var(--bg-app); }
  .seg::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .seg:hover { color: var(--fg); } .seg:hover::after { opacity: var(--layer-hover); } }
  .seg:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; box-shadow: 0 0 0 6px var(--ring-contrast); }
  .seg[aria-pressed="true"]::after { opacity: var(--layer-selected); }
  .seg[aria-disabled="true"] { color: var(--fg-muted); }
  .seg-track[data-size="md"] .seg { height: var(--size-8); padding: 0 var(--size-3) 0 calc(var(--size-3) + 24px); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .seg-track[data-size="md"] .seg[aria-pressed="true"] { padding-left: var(--size-3); }
  @media (width < 1024px) { .seg-track[data-size="md"] .seg { height: var(--row-touch); } }
  @media (prefers-reduced-motion: no-preference) { .seg:active { transform: scale(0.97); transition: transform var(--motion-fast) var(--ease-enter); } }
</style>
