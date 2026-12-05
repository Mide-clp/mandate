<!--
  Notes: a short list of plain sentences from the report (what it could not establish, the risks, pages it could not
  open), one per row with a quiet glyph, so a list of open questions reads as a list, not a paragraph.
  Props: items (strings), glyph (circle-help for unknowns, triangle-alert for risks, file-x for blocked pages).
-->
<script lang="ts">
  import { Glyph } from '#lib/components';
  import type { GlyphName } from '#lib/components/Glyph.svelte';
  let { items, glyph }: { items: string[]; glyph: GlyphName } = $props();
</script>

<ul class="notes" data-component="Notes">
  {#each items as t, i (i)}
    <li><Glyph name={glyph} /><span>{t}</span></li>
  {/each}
</ul>

<style>
  .notes { display: grid; margin: 0; }
  li { display: grid; grid-template-columns: 16px minmax(0, 1fr); gap: var(--size-2); align-items: baseline; padding: 6px 0; border-bottom: 1px solid var(--border-subtle); color: var(--fg); overflow-wrap: anywhere; }
  li :global(.glyph) { color: var(--fg-muted); translate: 0 2px; }
</style>
