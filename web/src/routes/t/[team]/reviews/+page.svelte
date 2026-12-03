<!-- S06 Daily rounds. Slice 1: the verdict from the rounds the agent took today. -->
<script lang="ts">
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import { plural } from '$lib/format';
  const team = getTeam();
  type Review = { id: number; at?: string; started_at?: string; created_at?: string };
  const reviews = new Resource(() => api<Review[]>(team.path('reviews')));
  const today = new Date().toISOString().slice(0, 10);
  const todays = $derived((reviews.data ?? []).filter((r) => (r.at ?? r.started_at ?? r.created_at ?? '').slice(0, 10) === today));
  const verdict = $derived(reviews.loading ? ' ' : reviews.error ? 'The rounds could not be read.' : todays.length ? `Today the agent looked at your treasury ${todays.length === 1 ? 'once' : plural(todays.length, 'time', 'times')}.` : 'The agent has not looked at your treasury yet today.');
</script>

<Screen title="The agent's rounds" {verdict} sub={reviews.data && !todays.length ? 'A few times a day the agent takes a closer look at your treasury and writes down what it decided.' : ''}>
  {#if reviews.loading}<section class="stage"><div class="stage-body"><Loading /></div></section>{:else}<Building what="Each round, one line per token with what the agent decided, and today's timeline." />{/if}
</Screen>
