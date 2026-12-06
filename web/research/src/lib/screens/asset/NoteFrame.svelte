<!--
  NoteFrame: the research note's columns. Desk: the outline rail on the left
  (168 px, sticky), the body in one reading column, the margin notes on the right (224 px: identity, the book, the
  next check). Under 1280 px the margin notes fold under the body; under 1024 px the rail goes (the summary bar holds
  the jump button) and everything is one column.
  Props: rail, body, notes (snippets).
  Hooks: [data-component="NoteFrame"].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { who } from '#lib/mandate/me.svelte';
  let { rail, body, notes }: { rail?: Snippet; body: Snippet; notes?: Snippet } = $props();
</script>

<div class="nf" data-component="NoteFrame">
  {#if rail}<div class="rail">{@render rail()}</div>{/if}
  <div class="body">{@render body()}</div>
  {#if notes}<aside class="notes" aria-label={who.admin ? 'Margin notes' : 'About this coin'}>{@render notes()}</aside>{/if}
</div>

<style>
  .nf { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-10); min-width: 0; }
  .rail { display: none; }
  .body { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-12); min-width: 0; align-content: start; }
  .notes { display: grid; gap: var(--size-6); align-content: start; min-width: 0; }
  /* a jump lands a part's heading below the top bar and the summary bar, not under them */
  .body :global(section), .body :global(h2) { scroll-margin-top: calc(var(--layout-topbar) + var(--size-16)); }
  @media (width >= 1024px) {
    .nf { grid-template-columns: 168px minmax(0, 1fr); gap: var(--size-10) var(--size-10); }
    .rail { display: block; grid-row: 1 / span 2; align-self: stretch; }
    .notes { grid-column: 2; grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); }
  }
  @media (width >= 1280px) {
    .nf { grid-template-columns: 168px minmax(0, 1fr) 224px; }
    .rail { grid-row: auto; }
    .notes { grid-column: 3; grid-template-columns: minmax(0, 1fr); position: sticky; top: calc(var(--layout-topbar) + var(--size-16)); align-self: start; }
  }
</style>
