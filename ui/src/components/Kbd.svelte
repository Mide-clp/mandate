<!--
  Kbd: one key cap or a chord. "mod+k" prints as the platform modifier, "g h" prints two caps joined by "then".
  JetBrains Mono 11, 1 px border, 6 px radius. Props: keys, muted (inside a tooltip).
-->
<script lang="ts">
  import { keyParts } from '../context/kbd';
  let { keys, muted = false }: { keys: string; muted?: boolean } = $props();
  const parts = $derived(keyParts(keys));
</script>

<span class="kbd-set" data-component="Kbd" class:muted>
  {#each parts as p, i (i)}
    {#if i > 0}<span class="then t-caption">then</span>{/if}
    <kbd class="kbd t-micro">{p}</kbd>
  {/each}
</span>

<style>
  .kbd-set { display: inline-flex; align-items: center; gap: var(--size-1); white-space: nowrap; }
  .kbd { display: inline-flex; align-items: center; justify-content: center; min-width: 20px; padding: 2px 5px; border: 1px solid var(--border); border-radius: var(--radius-md); color: inherit; }
  .then { color: var(--fg-muted); }
  .muted .kbd { border-color: var(--tooltip-fg-muted); color: var(--tooltip-fg); }
  .muted .then { color: var(--tooltip-fg-muted); }
</style>
