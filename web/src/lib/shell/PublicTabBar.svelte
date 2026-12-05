<!-- The phone tab bar of the public pages (64, under 1024): the five places, the current one in green ink
     (prototype m.js, scope public). -->
<script lang="ts">
  import { page } from '$app/state';
  import Icon from '$lib/ui/Icon.svelte';
  import { PLACES, placeOf } from './places';
  const cur = $derived(placeOf(page.url.pathname));
</script>

<nav class="tabbar" aria-label="Mandate">
  {#each PLACES as n (n.id)}
    <a href={n.href} aria-current={cur === n.id ? 'page' : undefined}><Icon name={n.icon} />{n.label}</a>
  {/each}
</nav>
