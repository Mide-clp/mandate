<!-- The phone tab bar (64): Home, Treasury, Problems, Record, More. The selected item is in green ink. -->
<script lang="ts">
  import { page } from '$app/state';
  import Icon from '$lib/ui/Icon.svelte';
  import { NAV, current } from './nav';
  let { team }: { team: number } = $props();
  const cur = $derived(current(page.url.pathname));
  const more = $derived(['more', 'controls', 'reviews', 'guide', 'account'].includes(cur));
</script>

<nav class="tabbar" aria-label="This team">
  {#each NAV.slice(0, 4) as n (n.id)}
    <a href="/t/{team}{n.path}" aria-current={cur === n.id ? 'page' : undefined}><Icon name={n.icon} />{n.label === 'Track record' ? 'Record' : n.label}</a>
  {/each}
  <a href="/t/{team}/more" aria-current={more ? 'page' : undefined}><Icon name="more" />More</a>
</nav>
