<script lang="ts">
  import { page } from '$app/state';
  import TeamFrame from '$lib/shell/TeamFrame.svelte';
  let { children } = $props();
  const id = $derived(Number(page.params.team));
</script>

{#key id}<TeamFrame {id}>{@render children()}</TeamFrame>{/key}
