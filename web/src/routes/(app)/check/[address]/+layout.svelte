<!-- Every page of one Squads. A team that keeps rules, opened by one of its members, starts with the team bar: Now,
     Check-up, Treasury research, Proposals and Rules. A Squads nobody keeps gets its two-place bar from the check-up
     and treasury pages themselves, once Mandate knows the address is a Squads. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { whatIs } from '$lib/lookup';
  import { looksLikeAddress } from '$lib/checkup';
  import { short } from '$lib/format';
  import { app } from '$lib/state/app.svelte';
  import { getPolicy, getProposals, teamAt, type TeamAt } from '$lib/squads/team';
  import { kept } from '$lib/squads/kept.svelte';
  import TeamBar from '$lib/squads/TeamBar.svelte';

  let { children }: { children: Snippet } = $props();
  // a vault's address in the link is replaced by its Squads' address, so every link to a Squads is the same one
  $effect(() => {
    const a = address;
    if (!looksLikeAddress(a)) return;
    whatIs(a).then((r) => {
      if (a !== address || r?.kind !== 'squads' || !r.id || r.id === a) return;
      const u = page.url;
      goto(u.pathname.replace(`/check/${encodeURIComponent(a)}`, `/check/${encodeURIComponent(r.id)}`).replace(`/check/${a}`, `/check/${r.id}`) + u.search, { replaceState: true });
    }, () => {});
  });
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
<!-- never a blank page: if a part of the page fails while drawing, the page says so and offers the way on -->
<svelte:boundary onerror={(e) => console.error(e)}>
  {@render children()}
  {#snippet failed(_e, reset)}
    <header class="ph">
      <p class="eyebrow"><a href="/check?all=1">Squads</a> · <span class="mono">{short(address)}</span></p>
      <h1 class="h1">Mandate could not open this Squads just now.</h1>
      <p class="lede">Nothing was changed. Try again, or go back to Squads.</p>
      <p class="act"><button class="btn go" onclick={reset}>Try again</button> <a class="btn" href="/check?all=1">Back to Squads</a></p>
    </header>
  {/snippet}
</svelte:boundary>
