<!-- Every page of one Squads starts with the team bar and its seven places, for every visitor.
     The places are Overview, Check-up, Treasury research, Members, Activity, Rules and Suggestions.
     The bar shows when Mandate knows that the address is a Squads.
     A wallet, or a vault with no known team, keeps its one page with no bar. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { squadsOf } from '$lib/lookup';
  import { looksLikeAddress } from '$lib/checkup';
  import { short } from '$lib/format';
  import { app } from '$lib/state/app.svelte';
  import { getPolicy, getSuggestions, openSuggestions, teamAt, type TeamAt } from '$lib/squads/team';
  import { kept } from '$lib/squads/kept.svelte';
  import { mine } from '$lib/squads/mine.svelte';
  import TeamBar, { type Place } from '$lib/squads/TeamBar.svelte';

  let { children }: { children: Snippet } = $props();
  const address = $derived((page.params.address ?? '').trim());
  // The link changes a vault address to its Squads address. Thus every link to a Squads is the same.
  let squads = $state('');
  $effect(() => {
    const a = address;
    squads = '';
    if (!looksLikeAddress(a)) return;
    // The members read says if it is a Squads. It spends no lookup, so the bar shows after today's lookups are used.
    squadsOf(a).then((id) => {
      if (a !== address || !id) return;
      if (id !== a) {
        const u = page.url;
        goto(u.pathname.replace(`/check/${encodeURIComponent(a)}`, `/check/${encodeURIComponent(id)}`).replace(`/check/${a}`, `/check/${id}`) + u.search, { replaceState: true });
        return;
      }
      squads = a;
    });
  });
  // A team that keeps rules, opened by a member: its name and the items that wait for its signers.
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
        return;
      }
      const p = await getPolicy(t.id).catch(() => null);
      if (a !== address) return;
      kept.set(a, !!p?.lines.length);
      team = t;
      getSuggestions(t.id).then((ss) => a === address && (waiting = openSuggestions(ss).length), () => {});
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
    if (p.includes('/suggestions')) return 'suggestions';
    if (p.endsWith('/rules')) return 'rules';
    if (p.endsWith('/keep')) return '';
    return 'now';
  });
</script>

{#if squads && squads === address && cur !== ''}<TeamBar address={squads} {name} {cur} {waiting} />{/if}
<!-- Never a blank page. If a part of the page fails to draw, the page says so and offers a next step. -->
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
