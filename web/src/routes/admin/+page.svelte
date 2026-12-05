<!-- S13 Admin, for the admin wallet only: who may see it. Usage, loops and teams need an admin API (API-GAPS); the page is not linked until then. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import PublicFrame from '$lib/shell/PublicFrame.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  const admin = $derived(app.me?.role === 'admin');
</script>

<PublicFrame scope={admin ? 'admin' : 'public'} title="Admin · Mandate">
  {#if !app.loaded}
    <Screen title="Admin" verdict=" " />
  {:else if admin}
    <Screen title="Admin" verdict="Shared usage, loops and teams for everyone on this service." sub="Teams appear by number only. A team's treasury, rules and notes are never shown here." />
  {:else}
    <Screen title="Not a page for this wallet" verdict="There is no page for you at this address." sub="Look up a coin or paste a wallet on Home. Your sign-in and teams are on Account.">
      {#snippet acts()}<a class="btn" href="/">Look up a coin</a><a class="btn alt" href="/account">Go to Account</a>{/snippet}
    </Screen>
  {/if}
</PublicFrame>
