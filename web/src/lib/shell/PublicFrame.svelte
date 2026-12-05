<!-- The frame of a page outside a team (Home, Holdings, Record, Activity, How it works, a coin, account, admin): top
     bar with the five places, no sidebar; on the phone the five places are a tab bar (not on admin). -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import TopBar from './TopBar.svelte';
  import PublicTabBar from './PublicTabBar.svelte';
  let { scope = 'public', title = 'Mandate', children }: { scope?: 'public' | 'account' | 'admin'; title?: string; children: Snippet } = $props();
</script>

<svelte:head><title>{title}</title></svelte:head>
<a class="skip" href="#main">Skip to the page</a>
<TopBar {scope} />
<div class="frame bare">{@render children()}</div>
{#if scope !== 'admin'}<PublicTabBar />{/if}
