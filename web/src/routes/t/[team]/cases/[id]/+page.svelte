<!-- S08 Problem. Slice 1: the verdict from the investigation's chosen fix. -->
<script lang="ts">
  import { page } from '$app/state';
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { num, usd } from '$lib/format';
  import type { Run } from '$lib/types';
  const team = getTeam();
  const id = page.params.id;
  const run = new Resource(() => api<Run>(team.path(`runs/${id}`)));
  const plan = $derived(run.data?.plans?.find((p) => p.id === run.data?.chosen_plan_id) ?? null);
  const verdict = $derived(run.loading ? ' ' : run.error ? run.error : plan ? `Sell ${num(plan.sell_amount)} ${plan.sell_symbol} for at least ${num(plan.expected_out)} ${plan.buy_symbol}.` : run.data?.status === 'done' ? 'The agent decided not to propose a fix.' : 'The agent is looking into it.');
</script>

<Screen title="Problem {id}" {verdict} sub={plan ? `About ${usd(plan.sell_usd)}.${plan.steps > 1 ? ` The first of ${plan.steps} steps.` : ''}` : ''}>
  {#snippet acts()}{#if run.data?.proposal_id}<a class="btn lg" href="/t/{team.id}/cases/{id}/proposal">See the fix to sign<Icon name="right" /></a>{/if}{/snippet}
  {#if run.loading}<section class="stage"><div class="stage-body"><Loading /></div></section>{:else}<Building what="The answer card (the fix, now and after against the limit), then why the agent thinks so." />{/if}
</Screen>
