<!-- S09 Fix to sign. Slice 1: the verdict from the filed proposal, or says plainly that none is filed. -->
<script lang="ts">
  import { page } from '$app/state';
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import type { Run } from '$lib/types';
  import { problemTitle } from '$lib/words';
  const team = getTeam();
  const id = page.params.id;
  const run = new Resource(() => api<Run>(team.path(`runs/${id}`)));
  const prop = $derived(team.proposals.find((p) => p.run_id === Number(id)) ?? null);
  const plan = $derived(run.data?.plans?.find((p) => p.id === run.data?.chosen_plan_id) ?? null);
  const line = $derived(team.policy?.lines.find((l) => l.number === run.data?.line_number) ?? null);
  const VERDICT: Record<string, string> = {
    drafted: 'Passed its safety checks. Being sent to Squads.',
    filed: 'In Squads, waiting for signatures.',
    approved: 'Signed. It waits to be carried out in Squads.',
    executed: 'Carried out. The tokens were swapped.',
    rejected: 'Rejected. Nothing was sold.',
    expired: 'Expired. Nothing was sold.',
    cancelled: 'Cancelled. Nothing was sold.',
    not_filed: 'Not sent to Squads.',
    guard_failed: 'Not sent: a safety check failed.',
    held: 'Held before it was sent to Squads.',
    failed: 'Not sent: Squads could not take it.'
  };
  const verdict = $derived(run.loading ? ' ' : run.error ? run.error : prop ? (VERDICT[prop.status] ?? prop.sentence) : 'No fix has been filed for this problem.');
</script>

<Screen title={line ? `Fix to sign · ${problemTitle(line, plan?.sell_symbol)}` : 'Fix to sign'} {verdict} sub={prop?.status === 'not_filed' ? prop.sentence : !prop ? 'Nothing moves until a fix is filed in Squads and enough signers approve it there.' : 'Signing happens in Squads, never here.'}>
  {#if run.loading}<section class="stage"><div class="stage-body"><Loading /></div></section>{:else}<Building what="What the treasury sends and gets, the four safety checks, and the signatures." />{/if}
</Screen>
