<!--
  Columns: the editorial asymmetric split (editorial signatures; Newsprint 8/4). The main column carries the screen's
  work; the side column carries context (the book, spending, filters, the selected record). Desk: 8fr and 4fr with a
  48 px gutter. Under 1024 px one column, main first.
  Props: main and side snippets, ratio ('8-4' default, '7-5' for screens whose side column holds a table).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { main, side, ratio = '8-4' }: { main: Snippet; side?: Snippet; ratio?: '8-4' | '7-5' } = $props();
</script>

<div class="cols" data-ratio={ratio} class:single={!side} data-component="Columns">
  <div class="main">{@render main()}</div>
  {#if side}<aside class="side" data-enter>{@render side()}</aside>{/if}
</div>

<style>
  .cols { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); }
  .main, .side { min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr); align-content: start; gap: var(--size-8); }
  @media (width >= 1024px) {
    .cols { grid-template-columns: minmax(0, 8fr) minmax(0, 4fr); gap: 0 var(--size-12); }
    .cols[data-ratio="7-5"] { grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); }
    .cols.single { grid-template-columns: minmax(0, 1fr); }
  }
</style>
