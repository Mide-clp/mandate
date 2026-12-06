<!-- Every page of one Squads. A team that keeps rules, opened by one of its members, starts with the team bar: Now,
     Check-up, Treasury research, Proposals and Rules. A Squads nobody keeps gets its two-place bar from the check-up
     and treasury pages themselves, once Mandate knows the address is a Squads. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import { getPolicy, getProposals, teamAt, type TeamAt } from '$lib/squads/team';
  import { kept } from '$lib/squads/kept.svelte';
  import TeamBar from '$lib/squads/TeamBar.svelte';

  let { children }: { children: Snippet } = $props();
  const address = $derived((page.params.address ?? '').trim());
  let team = $state<TeamAt | null>(null);
  let waiting = $state(0);
  $effect(() => {
    const a = address;
    void app.wallet;
    void app.me?.teams?.length;
    team = null;
    waiting = 0;
    kept.set(a, null);
    teamAt(a).then(async (t) => {
      if (a !== address) return;
      if (!t) return kept.set(a, false);
      const p = await getPolicy(t.id).catch(() => null);
      if (a !== address) return;
      const k = !!p?.lines.length;
      kept.set(a, k);
      if (!k) return;
      team = t;
      getProposals(t.id).then((ps) => a === address && (waiting = ps.filter((x) => x.status === 'filed' || x.status === 'approved').length), () => {});
    }, () => kept.set(a, false));
  });
  const cur = $derived.by(() => {
    const p = page.url.pathname;
    if (p.endsWith('/checkup')) return 'checkup';
    if (p.endsWith('/coins')) return 'coins';
    if (p.endsWith('/proposals') || p.includes('/fix/')) return 'proposals';
    if (p.endsWith('/rules')) return 'rules';
    if (p.endsWith('/keep')) return '';
    return 'now';
  });
</script>

{#if team && cur !== ''}<TeamBar address={team.treasury.multisig} name={team.name} kept cur={cur} {waiting} />{/if}
{@render children()}
