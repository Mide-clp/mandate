<!--
  Skeleton: the shared loading placeholder. It renders nothing for the first 300 ms.
  Then it shows blocks in bg.element and radius.sm. Their opacity pulses at motion.loop.
  Reduced motion: static at 0.7. The pulse stops on hover.
  It is aria-hidden, because the query region sets aria-busy.
  Props: lines, width, height (CSS lengths), gate (false renders at once, for stories).
-->
<script lang="ts">
  import { onMount } from 'svelte';
  let { lines = 1, width = '100%', height = 'var(--text-body-lh)', gate = true }: { lines?: number; width?: string; height?: string; gate?: boolean } = $props();
  let elapsed = $state(false);
  const show = $derived(!gate || elapsed);
  onMount(() => { if (gate) { const t = setTimeout(() => { elapsed = true; }, 300); return () => clearTimeout(t); } });
</script>

{#if show}
  <span class="skel-set" data-skeleton aria-hidden="true" data-component="Skeleton">
    {#each Array.from({ length: lines }) as _, i (i)}
      <span class="block" data-slot="skeleton" style:inline-size={i === lines - 1 && lines > 1 ? '60%' : width} style:block-size={height}></span>
    {/each}
  </span>
{/if}

<style>
  .skel-set { display: flex; flex-direction: column; gap: var(--size-2); inline-size: 100%; }
  .block { display: block; border-radius: var(--radius-sm); background: var(--bg-element); animation: skeleton-pulse var(--motion-loop) ease-in-out infinite alternate; }
  .block:hover { animation-play-state: paused; }
  @media (prefers-reduced-motion: reduce) { .block { animation: none; opacity: 0.7; } }
</style>
