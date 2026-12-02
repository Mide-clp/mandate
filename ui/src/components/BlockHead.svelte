<!--
  BlockHead: the head of a block (editorial signatures): a 2 px ink rule, then the block's micro-label on the left and
  one right-aligned caption meta (scope, units, freshness) on the right. Every block on a screen opens with one.
  Props: label, meta (string or snippet), id (for aria-labelledby on the block).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { label, meta, id }: { label: string; meta?: string | Snippet; id?: string } = $props();
</script>

<div class="bh" data-component="BlockHead">
  <h2 class="t-label label" {id}>{label}</h2>
  {#if meta}<span class="t-secondary meta">{#if typeof meta === 'string'}{meta}{:else}{@render meta()}{/if}</span>{/if}
</div>

<style>
  .bh { display: flex; align-items: baseline; justify-content: space-between; gap: var(--size-4); padding-top: var(--size-3); border-top: 2px solid var(--fg); }
  .label { margin: 0; }
  .meta { color: var(--fg-muted); text-align: right; }
</style>
