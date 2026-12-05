<!-- The snapshot line: on a copy with no keys that shows a snapshot of Mandate's own copy (GET /api/mode snapshot,
     snapshot_line), each page that shows its notes says so once, in the core's words, for example "A snapshot of
     Mandate's own copy, taken 11 Dec 2026. This copy has no keys, so it writes no notes of its own." as: line sits
     inside a page's Recording since line or bar; banner is the page's sample line under the head. A copy with keys
     renders nothing. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import Banner from './Banner.svelte';
  let { as = 'line' }: { as?: 'line' | 'banner' } = $props();
  const line = $derived(app.mode?.snapshot ? (app.mode.snapshot_line ?? '') : '');
</script>

{#if line}
  {#if as === 'banner'}
    <Banner kind="demo" icon="eye">{line}</Banner>
  {:else}
    <span class="snapline" data-component="SnapshotLine">{line}</span>
  {/if}
{/if}

<style>
  .snapline { font: 400 13px var(--f-form); color: var(--ink-soft); }
</style>
