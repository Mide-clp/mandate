<!-- Loading: rounded grey shapes of the final rows, shown only after 300 ms so a quick answer never flashes them.
     The region says it is busy. (The prototype's .skel shapes; @platform/ui's Skeleton has the same gate but
     cannot be type-checked from this app yet: requests/mandate.md.) -->
<script lang="ts">
  import { onMount } from 'svelte';
  let { rows = 4, label = 'Loading' }: { rows?: number; label?: string } = $props();
  let show = $state(false);
  onMount(() => {
    const t = setTimeout(() => (show = true), 300);
    return () => clearTimeout(t);
  });
</script>

<div class="load" aria-busy="true" aria-label={label}>
  {#if show}
    {#each Array.from({ length: rows }) as _, i (i)}
      <div class="row">
        <span class="skel" style="width:36px;height:36px;border-radius:10px"></span>
        <span class="lines"><span class="skel" style="height:14px;width:40%"></span><span class="skel" style="height:12px;width:70%"></span></span>
        <span class="skel" style="height:22px;width:84px;border-radius:11px"></span>
      </div>
    {/each}
  {/if}
</div>

<style>
  .load { display: grid; min-height: 72px; }
  .row { display: grid; grid-template-columns: 36px minmax(0, 1fr) 96px; gap: 16px; align-items: center; min-height: 72px; padding: 10px 12px; }
  .row + .row { box-shadow: 0 -1px 0 var(--rule); }
  .lines { display: grid; gap: 8px; }
  @media (prefers-reduced-motion: no-preference) {
    .skel { animation: pulse 1200ms ease-in-out infinite alternate; }
  }
  @keyframes pulse { to { opacity: 0.55; } }
</style>
