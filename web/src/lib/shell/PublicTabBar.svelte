<!-- The phone tab bar of the public pages (64, under 1024): Coins, Record, Wallets, Squads and More, the current one in
     green ink. More is current on Activity and How it works, which it lists. -->
<script lang="ts">
  import { page } from '$app/state';
  import Icon from '$lib/ui/Icon.svelte';
  import { TABS, UNDER_MORE, placeOf } from './places';
  const cur = $derived(placeOf(page.url.pathname));
  const on = (id: string) => cur === id || (id === 'more' && !!cur && UNDER_MORE.includes(cur));
</script>

<nav class="tabbar" aria-label="Mandate">
  {#each TABS as n (n.id)}
    <a href={n.href} aria-current={on(n.id) ? 'page' : undefined}><Icon name={n.icon} />{n.label}</a>
  {/each}
</nav>
