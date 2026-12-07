<!-- "Enter another address": opens the lookup field here, on the same page, focused. What is entered is looked up
     and opens the wallet, the coin or the Squads, as the field at the top does. -->
<script lang="ts">
  import { tick } from 'svelte';
  import Lookup from './Lookup.svelte';

  let { label = 'Enter another address', go = false }: { label?: string; go?: boolean } = $props();
  let open = $state(false);
  let look: Lookup | undefined = $state();
  async function show() {
    open = true;
    await tick();
    look?.focus();
  }
</script>

{#if open}
  <div class="another"><Lookup big bind:this={look} ondone={() => (open = false)} /></div>
{:else}
  <button class="btn" class:go type="button" onclick={show}>{label}</button>
{/if}

<style>
  .another { width: 100%; max-width: 640px; margin-top: 4px; }
</style>
