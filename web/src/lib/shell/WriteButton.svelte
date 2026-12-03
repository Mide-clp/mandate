<!-- A control that changes the team. A member gets the control; a visitor gets "Sign in to do this for your team". -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { app } from '$lib/state/app.svelte';
  import { getTeam } from '$lib/state/team.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  let { children, lg = false }: { children: Snippet; lg?: boolean } = $props();
  const team = getTeam();
</script>

{#if team?.canWrite}{@render children()}{:else}<button class="btn alt" class:lg onclick={() => app.openSignIn()}><Icon name="wallet" />Sign in to do this for your team</button>{/if}
