<!-- S13 Admin, for the service operator only. Slice 1: who may see it; usage, loops and teams come next. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  const admin = $derived(app.me?.role === 'admin');
</script>

<PublicFrame scope={admin ? 'admin' : 'public'} title="Admin · Mandate">
  {#if !app.loaded}
    <Screen title="Admin" verdict=" " />
  {:else if admin}
    <Screen title="Admin" verdict="Shared usage, loops and teams for everyone on this service." sub="Teams appear by number only. A team's treasury, rules and notes are never shown here.">
      <Building what="Shared usage by hour and team, the loops with Pause for everyone, and the teams." />
    </Screen>
  {:else}
    <Screen title="Admin" verdict="This page is for the service operator." sub="Nothing about any team is shown here.">
      {#snippet acts()}<a class="btn alt" href="/">Back to Mandate</a>{/snippet}
    </Screen>
  {/if}
</PublicFrame>
