<!-- A link to a coin's research address opens the coin's page at its research. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  onMount(() => goto(`/coin/${encodeURIComponent(page.params.q ?? '')}#research`, { replaceState: true }));
</script>
