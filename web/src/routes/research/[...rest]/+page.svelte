<!-- Research is its own build under /research. When the service hands this build an address under /research (it
     does so for any path that names no file), the page passes the address on to the research build's own page. -->
<script lang="ts">
  import { onMount } from 'svelte';
  onMount(() => {
    location.replace('/research/200.html?to=' + encodeURIComponent(location.pathname + location.search + location.hash));
  });
</script>

<svelte:head><title>Research · Mandate</title></svelte:head>
