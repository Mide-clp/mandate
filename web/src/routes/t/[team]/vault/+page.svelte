<!-- S05 Treasury. Slice 1: the verdict from the vault (the largest holding's share, the total). -->
<script lang="ts">
  import { api } from '$lib/api';
  import { getTeam } from '$lib/state/team.svelte';
  import { Resource } from '$lib/state/resource.svelte';
  import Screen from '$lib/shell/Screen.svelte';
  import Building from '$lib/shell/Building.svelte';
  import Loading from '$lib/ui/Loading.svelte';
  import Icon from '$lib/ui/Icon.svelte';
  import { usd, pct } from '$lib/format';
  import type { Vault } from '$lib/types';
  const team = getTeam();
  const vault = new Resource(() => api<Vault>(team.path('vault')));
  const top = $derived([...(vault.data?.holdings ?? [])].filter((h) => !h.stable && h.share != null).sort((a, b) => (b.share ?? 0) - (a.share ?? 0))[0]);
  const runId = $derived(team.policy?.lines.find((l) => l.open_breach)?.open_breach?.run_id ?? null);
  const verdict = $derived(vault.loading ? '' : vault.error ? 'The treasury could not be read.' : !vault.data?.holdings.length ? 'The treasury holds nothing Mandate can price yet.' : top ? `${top.symbol} is ${(top.share ?? 0) >= 0.45 && (top.share ?? 0) <= 0.55 ? 'half' : pct(top.share, 0) + ' of'} your treasury.` : 'Your treasury is all in stablecoins.');
</script>

<Screen title="Treasury" verdict={verdict || ' '} sub={vault.data?.total_usd != null ? `${usd(vault.data.total_usd)} in the treasury.` : vault.error}>
  {#snippet acts()}{#if runId}<a class="btn lg" href="/t/{team.id}/cases/{runId}">See the problem<Icon name="right" /></a>{/if}{/snippet}
  {#if vault.loading}<section class="stage"><div class="stage-body"><Loading /></div></section>{:else}<Building what="The treasury as one bar, what you hold token by token, and who can sign." />{/if}
</Screen>
