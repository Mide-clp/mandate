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
  const team = getTeam();
  const id = page.params.id;
  const run = new Resource(() => api<Run>(team.path(`runs/${id}`)));
  const verdict = $derived(run.loading ? ' ' : run.error ? run.error : run.data?.proposal_id ? `Fix ${run.data.proposal_id} is in Squads, waiting for signatures.` : 'No fix has been filed for this problem.');
</script>

<Screen title="Fix to sign" {verdict} sub={run.data && !run.data.proposal_id ? 'Nothing moves until a fix is filed in Squads and enough signers approve it there.' : 'Signing happens in Squads, never here.'}>
  {#if run.loading}<section class="stage"><div class="stage-body"><Loading /></div></section>{:else}<Building what="What the treasury sends and gets, the four safety checks, and the signatures." />{/if}
</Screen>
