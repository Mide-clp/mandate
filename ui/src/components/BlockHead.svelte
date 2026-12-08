<!--
  BlockHead: the head of a block. Each block on a screen starts with one.
  It shows the rule (rule.color, rule.width; a quiet hairline by default).
  Below the rule, the block name (14/20 semibold) is on the left.
  One right-aligned caption meta (scope, units, freshness) is on the right.
  Props: label, meta (string or snippet), id (for aria-labelledby on the block).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  let { label, meta, id }: { label: string; meta?: string | Snippet; id?: string } = $props();
</script>

<div class="bh" data-component="BlockHead">
  <h2 class="t-body label" {id}>{label}</h2>
  {#if meta}<span class="t-secondary meta">{#if typeof meta === 'string'}{meta}{:else}{@render meta()}{/if}</span>{/if}
</div>

<style>
  .bh { display: flex; align-items: baseline; justify-content: space-between; gap: var(--size-4); padding-top: var(--size-3); border-top: var(--rule-width, 1px) solid var(--rule-color, var(--border-subtle)); }
  .label { margin: 0; font-weight: var(--weight-title, 600); }
  .meta { color: var(--fg-muted); text-align: right; }
</style>
