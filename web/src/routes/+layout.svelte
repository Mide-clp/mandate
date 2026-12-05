<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '$lib/state/app.svelte';
  let { children } = $props();
  onMount(() => {
    app.initTheme();
    app.refresh();
  });
</script>

{@render children()}
