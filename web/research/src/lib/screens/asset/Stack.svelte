<!--
  Stack: the note's vertical rhythm inside a part (the asset page redesign), so the route carries no layout classes
  (stack skill). Children stack with one gap; `row` lays them in a wrapping row, centred on the cross axis instead.
  Props: gap ('sm' | 'md' | 'lg'), row, children. Extra attributes (data-*) pass to the element.
  Hooks: [data-component="Stack"].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { gap = 'md', row = false, children, ...rest }: { gap?: 'sm' | 'md' | 'lg'; row?: boolean; children: Snippet; [k: string]: unknown } = $props();
</script>

<div class="stack" class:row data-gap={gap} data-component="Stack" {...rest}>{@render children()}</div>

<style>
  .stack { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-4); min-width: 0; align-content: start; }
  .stack[data-gap="sm"] { gap: var(--size-2); }
  .stack[data-gap="lg"] { gap: var(--size-6); }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  .stack > :global(p) { margin: 0; }
</style>
