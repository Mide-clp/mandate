<!-- S04 Home. Slice 1: the verdict from the team's data (treasury total, broken rules) and the one action; the fix
     card and the rules list come with the screens build. -->
<script lang="ts">
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { usd, every } from '$lib/format';
  import { app } from '$lib/state/app.svelte';
  import { plain, problemWords } from '$lib/words';
  import type { Vault } from '$lib/types';
  const team = getTeam();
  const vault = new Resource(() => api<Vault>(team.path('vault')));
  const broken = $derived((team.policy?.lines ?? []).filter((l) => l.state === 'breached'));
  const first = $derived(broken[0]);
  const total = $derived(vault.data?.total_usd ?? null);
  const filed = $derived(team.proposals.find((p) => p.status === 'filed' || p.status === 'approved'));
  const runId = $derived(first?.open_breach?.run_id ?? null);
</script>

<Screen title="Home" sub={first?.reading?.sentence ? plain(first.reading.sentence, team.policy?.lines) : (team.policy?.lines.length ? `The agent checks ${every(app.mode?.check_minutes)}.` : '')}>
  {#snippet verdict()}
    {#if team.loading || vault.loading}&nbsp;{:else if !team.policy?.lines.length}No rules yet. Start with the ones most treasuries use.{:else}{total != null ? `${usd(total)} in the treasury. ` : ''}{#if broken.length === 1}<span class="br">One problem:</span> {problemWords(first)}.{:else if broken.length > 1}<span class="br">{broken.length} problems.</span>{:else}Every rule holds.{/if}{/if}
  {/snippet}
  {#snippet acts()}
    {#if team.isDemo}{:else if filed}<a class="btn lg" href="/t/{team.id}/cases/{runId ?? ''}/proposal"><Icon name="pen" />Sign the fix in Squads</a>{:else if runId}<a class="btn" href="/t/{team.id}/cases/{runId}">See the problem<Icon name="right" /></a>{/if}
  {/snippet}
  {#if team.loading}<section class="stage"><div class="stage-body"><Loading rows={5} label="Loading the rules" /></div></section>{:else}<Building what="The fix card (the broken rule with its gauge, the fix with its signatures) and the list of rules." />{/if}
</Screen>
