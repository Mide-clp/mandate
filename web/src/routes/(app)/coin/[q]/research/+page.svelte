<!-- The old address of a coin's deep dive. There is one page for a coin now: this opens it at its research. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  onMount(() => goto(`/coin/${encodeURIComponent(page.params.q ?? '')}#research`, { replaceState: true }));
</script>
