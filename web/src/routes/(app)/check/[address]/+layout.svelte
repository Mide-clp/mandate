<!-- Every page of one Squads starts with the team bar and its seven places, for every visitor: Overview, Check-up,
     Treasury research, Members, Activity, Rules and Proposals. The bar is drawn once Mandate knows the address is a
     Squads; a wallet, or a vault whose team is not found, keeps its one page with no bar. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { whatIs } from '$lib/lookup';
  import { looksLikeAddress } from '$lib/checkup';
  import { short } from '$lib/format';
  import { app } from '$lib/state/app.svelte';
  import { getPolicy, getProposals, teamAt, type TeamAt } from '$lib/squads/team';
  import { getChainProposals, getMembers } from '$lib/squads/one';
  import { kept } from '$lib/squads/kept.svelte';
  import { mine } from '$lib/squads/mine.svelte';
  import TeamBar, { type Place } from '$lib/squads/TeamBar.svelte';

  let { children }: { children: Snippet } = $props();
  const address = $derived((page.params.address ?? '').trim());
  // a vault's address in the link is replaced by its Squads' address, so every link to a Squads is the same one
  let squads = $state('');
  $effect(() => {
    const a = address;
    squads = '';
    if (!looksLikeAddress(a)) return;
    whatIs(a).then((r) => {
      if (a !== address || r?.kind !== 'squads') return;
      if (r.id && r.id !== a) {
        const u = page.url;
        goto(u.pathname.replace(`/check/${encodeURIComponent(a)}`, `/check/${encodeURIComponent(r.id)}`).replace(`/check/${a}`, `/check/${r.id}`) + u.search, { replaceState: true });
        return;
      }
      squads = a;
    }, () => {});
  });
  // a team that keeps rules, opened by one of its members: its name and what waits for its signers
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
      if (!t) {
        kept.set(a, false);
        // a member of a Squads nobody keeps: what waits is read from Solana
        if (app.signedIn && looksLikeAddress(a))
          getMembers(a, app.wallet ?? '').then((m) => {
            if (a !== address || !m.you_member) return;
            getChainProposals(a).then((p) => a === address && (waiting = p.counts.waiting), () => {});
          }, () => {});
        return;
      }
      const p = await getPolicy(t.id).catch(() => null);
      if (a !== address) return;
      kept.set(a, !!p?.lines.length);
      team = t;
      getProposals(t.id).then((ps) => a === address && (waiting = ps.filter((x) => x.status === 'filed' || x.status === 'approved').length), () => {});
    }, () => kept.set(a, false));
  });
  $effect(() => {
    void app.wallet;
    mine.load();
  });
  const name = $derived(team?.name || mine.of(squads)?.name || '');
  const cur = $derived.by<Place>(() => {
    const p = page.url.pathname;
    if (p.endsWith('/checkup')) return 'checkup';
    if (p.endsWith('/coins')) return 'coins';
    if (p.endsWith('/members')) return 'members';
    if (p.endsWith('/activity')) return 'activity';
    if (p.endsWith('/proposals') || p.includes('/fix/')) return 'proposals';
    if (p.endsWith('/rules')) return 'rules';
    if (p.endsWith('/keep')) return '';
    return 'now';
  });
</script>

{#if squads && squads === address && cur !== ''}<TeamBar address={squads} {name} {cur} {waiting} />{/if}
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
