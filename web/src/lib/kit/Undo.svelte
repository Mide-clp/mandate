<!-- The one undo line after a wallet was removed: "Removed <name>." and Undo, for 10 seconds, above the phone tabs. -->
<script lang="ts">
  import { view } from '$lib/state/view.svelte';
  import { short } from '$lib/format';
  const r = $derived(view.removed);
</script>

{#if r}
  <div class="undo" role="status">
    <span>Removed {r.c.label || short(r.c.address)}.</span>
    <button onclick={() => view.undo()}>Undo</button>
  </div>
{/if}

<style>
  .undo { position: fixed; left: 50%; transform: translateX(-50%); bottom: 24px; z-index: 60; display: flex; gap: 16px; align-items: center; max-width: calc(100vw - 32px); padding: 10px 16px; border-radius: var(--r); background: var(--ink); color: var(--paper); font-size: 14.5px; box-shadow: 0 4px 16px rgb(0 0 0 / 0.2); }
  .undo button { background: none; border: 0; padding: 4px 0; font: inherit; font-weight: 600; color: inherit; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  @media (max-width: 860px) { .undo { bottom: calc(72px + env(safe-area-inset-bottom)); } }
</style>
