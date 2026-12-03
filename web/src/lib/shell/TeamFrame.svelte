<!-- The frame of every team screen: top bar, sidebar, the screen, the phone tab bar. Loads what the shell prints. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { TeamState, setTeam } from '$lib/state/team.svelte';
  import { app } from '$lib/state/app.svelte';
  import { Evidence, setEvidence } from '$lib/state/evidence.svelte';
  import { page } from '$app/state';
  import TopBar from './TopBar.svelte';
  import Sidebar from './Sidebar.svelte';
  import TabBar from './TabBar.svelte';
  import Screen from './Screen.svelte';
  let { id, children }: { id: number; children: Snippet } = $props();
  // svelte-ignore state_referenced_locally
  const team = new TeamState(id);
  setTeam(team);
  // svelte-ignore state_referenced_locally
  const evidence = new Evidence(id);
  setEvidence(evidence);
  // a figure's panel belongs to the screen it was opened on
  $effect(() => {
    page.url.pathname;
    evidence.close();
  });
  team.load();
  const title = $derived(team.name ? `${team.isDemo && !team.canWrite ? 'Demo team' : team.name} · Mandate` : 'Mandate');
</script>

<svelte:head><title>{title}</title></svelte:head>
<a class="skip" href="#main">Skip to the page</a>
{#if team.missing}
  <TopBar scope="public" />
  <div class="frame bare">
    <Screen title="Team" verdict="There is no such team, or you are not a member of it." sub={app.signedIn ? 'Open one of your teams from your account, or connect your Squads.' : 'Sign in with a wallet that can sign for the team.'}>
      {#snippet acts()}{#if app.signedIn}<a class="btn" href="/account">Open your account</a>{:else}<button class="btn" onclick={() => app.openSignIn()}>Sign in</button>{/if}{/snippet}
    </Screen>
  </div>
{:else}
  <TopBar scope="team" {team} />
  <div class="frame">
    <Sidebar {team} />
    {@render children()}
  </div>
  <TabBar team={id} />
{/if}
