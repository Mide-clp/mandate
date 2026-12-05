<!-- The banners every screen carries, at most one of each kind: the team stopped (with Resume for a member), and
     Mandate paused for every team. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import { getTeam } from '$lib/state/team.svelte';
  import type { Kill } from '$lib/types';
  import Banner from '$lib/ui/Banner.svelte';
  import { hhmm, short } from '$lib/format';
  import { ApiError } from '$lib/api';
  let { kill = null }: { kill?: Kill | null } = $props();
  const team = getTeam();
  const k = $derived(team ? team.kill : kill);
  let err = $state('');
  async function resume() {
    try {
      await team?.setStopped(false);
    } catch (e) {
      err = e instanceof ApiError ? e.sentence : 'It did not resume. Try again.';
    }
  }
  const who = (by: string | null) => (!by ? 'a member' : by === 'operator' ? 'Mandate' : short(by));
</script>

{#if k?.killed && k.by_service}
  <Banner icon="pause"><b>Mandate is paused for every team</b> since {hhmm(k.at)} UTC. Your signers can still approve or reject in Squads.</Banner>
{:else if k?.killed}
  <Banner kind="stop" icon="stop">
    <b>Stopped</b> by {who(k.by)} at {hhmm(k.at)} UTC. Checks, closer looks, looking into problems and proposing fixes are all off. Your signers can still approve or reject in Squads.{#if err} {err}{/if}
    {#snippet action()}{#if team?.canWrite}<button class="btn sm alt" onclick={resume}>Resume</button>{:else}<span></span>{/if}{/snippet}
  </Banner>
{/if}
