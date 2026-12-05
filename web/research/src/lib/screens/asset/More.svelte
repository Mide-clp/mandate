<!--
  More: a quiet disclosure for the note's secondary detail (the asset page redesign: raw provider errors, every claim,
  each screening rule, the score's components, the version history). A text button with a chevron says what opens and
  how much; the region renders only while open. One tab stop; Enter or Space toggles.
  Props: label (closed wording, e.g. "Show the 31 open questions"), less (open wording, default "Show less"), open
  (bindable), children.
  Hooks: [data-component="More"], [data-more-open].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  let { label, less = 'Show less', open = $bindable(false), children }: { label: string; less?: string; open?: boolean; children: Snippet } = $props();
  const uid = $props.id();
</script>

<div class="more" data-component="More" data-more-open={open ? 'true' : undefined}>
  <button type="button" class="t-secondary tog" aria-expanded={open} aria-controls={`${uid}-r`} onclick={() => (open = !open)}>
    <Glyph name={open ? 'chevron-up' : 'chevron-down'} size={16} />{open ? less : label}
  </button>
  {#if open}<div class="region" id={`${uid}-r`}>{@render children()}</div>{/if}
</div>

<style>
  .more { display: grid; gap: var(--size-3); min-width: 0; }
  .tog { justify-self: start; display: inline-flex; align-items: center; gap: var(--size-1); min-height: var(--size-8); color: var(--fg); cursor: pointer; text-decoration: underline; text-decoration-color: var(--border-strong); text-underline-offset: 3px; }
  @media (width < 1024px) { .tog { min-height: var(--row-touch, 44px); } }
  .tog:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; border-radius: var(--radius-md); }
  .region { display: grid; gap: var(--size-3); min-width: 0; }
</style>
