<!-- The banners every screen carries, at most one of each kind: recorded data (GET /api/mode), the demo team for a
     visitor, the team stopped (with Resume for a member), checks paused for everyone by the service. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import { getTeam } from '$lib/state/team.svelte';
  import type { Kill } from '$lib/types';
  import Banner from '$lib/ui/Banner.svelte';
  import { hhmm, short, longDay } from '$lib/format';
  import { ApiError } from '$lib/api';
  // sample={false}: the page says sample data in its own words (the front door, a check-up's own banner)
  let { kill = null, sample = true }: { kill?: Kill | null; sample?: boolean } = $props();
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
  const who = (by: string | null) => (!by ? 'a member' : by === 'operator' ? 'the operator' : short(by));
</script>

{#if k?.killed && k.by_service}
  <Banner icon="pause"><b>Checks are paused for everyone</b> since {hhmm(k.at)} by the people who run Mandate. Signers can still act in Squads.</Banner>
{:else if k?.killed}
  <Banner kind="stop" icon="stop">
    <b>Stopped</b> by {who(k.by)} at {hhmm(k.at)}. Checks, closer looks, looking into problems and proposing fixes are all off. Signers can still act in Squads.{#if err} {err}{/if}
    {#snippet action()}{#if team?.canWrite}<button class="btn sm alt" onclick={resume}>Resume</button>{:else}<span></span>{/if}{/snippet}
  </Banner>
{/if}
{#if sample && app.recorded && app.mode?.data_label === 'synthetic'}
  <Banner kind="demo" icon="eye"><b>Sample data.</b> This is a made-up example team. Nothing here is live.</Banner>
{:else if sample && app.recorded}
  <Banner kind="demo" icon="eye"><b>Sample data.</b> {app.mode?.recorded_on ? `This is an example team, recorded on ${longDay(app.mode.recorded_on)}.` : 'This is an example team.'} Nothing here is live.</Banner>
{:else if sample && team?.isDemo && !team.canWrite}
  <Banner kind="demo" icon="eye">
    <b>Sample data.</b> This is an example team. Nothing here is live and nothing can be changed.
    {#snippet action()}<button class="btn sm" onclick={() => app.openSignIn()}>Sign in to use it for your team</button>{/snippet}
  </Banner>
{/if}
