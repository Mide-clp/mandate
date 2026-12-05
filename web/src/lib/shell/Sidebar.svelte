<!-- The sidebar (240, white, full height): five places, then More; the selected one is a solid green pill.
     Badges: Home counts broken rules (red tint), Problems counts open ones (grey). Foot: the agent's limits on
     green tint, then the CoinGecko attribution. -->
<script lang="ts">
  import { page } from '$app/state';
  import type { TeamState } from '$lib/state/team.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { NAV, moreFor, current } from './nav';
  let { team }: { team: TeamState } = $props();
  const cur = $derived(current(page.url.pathname));
  const fresh = $derived(!!team.policy && team.policy.lines.length === 0);
  const href = (path: string, id: string) => (id === 'guide' ? '/guide' : id === 'account' ? '/account' : `/t/${team.id}${path}`);
</script>

<nav class="nav" aria-label="This team">
  {#each NAV as n (n.id)}
    <a href={href(n.path, n.id)} aria-current={cur === n.id ? 'page' : undefined}>
      <i><Icon name={n.icon} /></i><span>{n.label}</span>
      {#if n.id === 'home' && team.broken && !fresh}<span class="navn bad" title="{team.broken} broken">{team.broken}</span>{/if}
      {#if n.id === 'cases' && team.policy && !fresh && team.openProblems > 0}<span class="navn" title="{team.openProblems} open">{team.openProblems}</span>{/if}
    </a>
  {/each}
  <div class="lab">More</div>
  {#each moreFor(team.hasReviews) as n (n.id)}
    <a href={href(n.path, n.id)} aria-current={cur === n.id ? 'page' : undefined}><i><Icon name={n.icon} /></i><span>{n.label}</span></a>
  {/each}
  <div class="agent"><b>The agent</b>It can suggest a fix. It can never sign or move money.</div>
  <div class="attr">Data by CoinGecko API</div>
</nav>
