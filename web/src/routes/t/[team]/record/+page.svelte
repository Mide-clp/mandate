<!-- S10 Track record. Slice 1: the verdict is the record's own sentence. -->
<script lang="ts">
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  const team = getTeam();
  const record = new Resource(() => api<{ sentence: string; counts: { graded: number; held_up: number; due: number } }>(team.path('record')));
  const verdict = $derived(record.loading ? ' ' : record.error || (record.data?.counts.graded ? `When the agent acted, your rules held ${record.data.counts.held_up} times out of ${record.data.counts.graded}.` : 'No advice has been graded yet.'));
</script>

<Screen title="Track record" {verdict} sub={record.data && !record.data.counts.graded ? record.data.sentence.replace(/^No advice has been graded yet; /, '').replace(/^./, (c) => c.toUpperCase()) : ''}>
  {#if record.loading}<section class="stage"><div class="stage-body"><Loading /></div></section>{:else}<Building what="Each fix against doing nothing, with its grade at 7 and 30 days." />{/if}
</Screen>
