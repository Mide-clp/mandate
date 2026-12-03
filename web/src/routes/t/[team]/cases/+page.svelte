<!-- S07 Problems. Slice 1: the verdict from the open problems (rules outside their limit with a problem open). -->
<script lang="ts">
  import { getTeam } from '$lib/state/team.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { plural } from '$lib/format';
  const team = getTeam();
  const open = $derived((team.policy?.lines ?? []).filter((l) => l.open_breach));
  const waiting = $derived(team.proposals.some((p) => p.state === 'filed' || p.state === 'approved'));
  const verdict = $derived(team.loading ? ' ' : open.length === 0 ? 'No open problems.' : open.length === 1 ? (waiting ? 'One open problem, waiting for a signature.' : 'One open problem. The agent is on it.') : `${plural(open.length, 'open problem', 'open problems')}.`);
</script>

<Screen title="Problems" {verdict} sub={open.length ? '' : 'A problem opens when a rule stays outside its limit for the checks it asks for.'}>
  {#snippet acts()}{#if open.length === 1 && open[0].open_breach?.run_id}<a class="btn lg" href="/t/{team.id}/cases/{open[0].open_breach.run_id}">Open it<Icon name="right" /></a>{/if}{/snippet}
  {#if team.loading}<section class="stage"><div class="stage-body"><Loading /></div></section>{:else}<Building what="Every problem in one card, each with its 11-step track and where it stands." />{/if}
</Screen>
