<!-- S11 Controls. Slice 1: the verdict from the switches and the day's spend; Stop everything is the action. -->
<script lang="ts">
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  import WriteButton from '$lib/shell/WriteButton.svelte';
  import StopDialog from '$lib/shell/StopDialog.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { usd2 } from '$lib/format';
  const team = getTeam();
  type Controls = { killed: boolean; parts: { part: string; paused: boolean }[]; costs: { today_usd: number; daily_budget_usd: number } };
  const controls = new Resource(() => api<Controls>(team.path('controls')));
  let stop = $state(false);
  const paused = $derived((controls.data?.parts ?? []).filter((p) => p.paused).length);
  const verdict = $derived(controls.loading ? ' ' : controls.error || (team.stopped || controls.data?.killed ? 'Everything is stopped. Nothing is checked or proposed.' : paused ? 'The agent is partly paused.' : 'The agent is on. It can propose fixes; it can never sign or move money.'));
</script>

<Screen title="Controls" {verdict} sub={controls.data ? `${usd2(controls.data.costs.today_usd)} of ${usd2(controls.data.costs.daily_budget_usd)} spent today.` : ''}>
  {#snippet acts()}{#if !team.stopped && !team.isDemo}<WriteButton><button class="btn danger" onclick={() => (stop = true)}><Icon name="stop" />Stop everything</button></WriteButton>{/if}{/snippet}
  {#if controls.loading}<section class="stage"><div class="stage-body"><Loading /></div></section>{:else}<Building what="The line from your treasury to Squads with its three switches, what the agent may spend, its key and the members." />{/if}
</Screen>
{#if stop}<StopDialog {team} onclose={() => (stop = false)} />{/if}
