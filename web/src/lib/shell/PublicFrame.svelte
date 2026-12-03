<!-- The frame of a page outside a team (front door, account, admin, guide): top bar, no sidebar. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import TopBar from './TopBar.svelte';
  let { scope = 'public', title = 'Mandate', children }: { scope?: 'public' | 'account' | 'admin'; title?: string; children: Snippet } = $props();
</script>

<svelte:head><title>{title}</title></svelte:head>
<a class="skip" href="#main">Skip to the page</a>
<TopBar {scope} />
<div class="frame bare">{@render children()}</div>
