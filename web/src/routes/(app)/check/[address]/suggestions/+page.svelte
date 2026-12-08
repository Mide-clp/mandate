<!-- Suggestions of one kept team: each change that Mandate suggested when a rule broke. Open ones first, then newest.
     Each shows its result: done when Solana shows the change, or dismissed by a member.
     Below them are the team's own proposals in Squads, read-only.
     Mandate builds no transaction and signs nothing. A member proposes the change in Squads. -->
<script lang="ts">
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import { FIXED, getSuggestions, teamAt, teamTitle, withdrawn, type Suggestion, type TeamAt } from '$lib/squads/team';
  import { ddt } from '$lib/desk';
  import type { St } from '$lib/kit/icons';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  import MembersOnly from '$lib/squads/MembersOnly.svelte';
  import ChainProposals from '$lib/squads/ChainProposals.svelte';

  const address = $derived((page.params.address ?? '').trim());
  const base = $derived(`/check/${encodeURIComponent(address)}`);
  let team = $state<TeamAt | null | undefined>(undefined);
  let ss = $state<Suggestion[] | null>(null);
  let err = $state('');
  let turn = $state(0);
  $effect(() => {
    const a = address;
    void app.wallet;
    void app.me?.teams?.length;
    void turn;
    team = undefined;
    ss = null;
    err = '';
    teamAt(a).then(async (t) => {
      if (a !== address) return;
      team = t;
      if (!t) return;
      try {
        const x = await getSuggestions(t.id);
        if (a === address) ss = x;
      } catch {
        if (a === address) err = 'Mandate could not read the suggestions just now.';
      }
    }, () => a === address && (team = null));
  });

  const MARK: Record<Suggestion['state'], [St, string]> = { open: ['out', 'Open'], done: ['holds', 'Done'], dismissed: ['unknown', 'Dismissed'] };
  const sorted = $derived([...(ss ?? [])].sort((a, b) => Number(b.state === 'open') - Number(a.state === 'open') || b.created_at.localeCompare(a.created_at)));
  const count = (k: Suggestion['state']) => (ss ?? []).filter((s) => s.state === k).length;
  const open = $derived(count('open'));
  const wd = $derived((ss ?? []).filter(withdrawn).length);
  const head = $derived(
    !ss ? '' : open === 1 ? 'One suggested change is open.' : open ? `${open} suggested changes are open.` : ss.length ? 'No suggested change is open.' : 'Mandate has suggested no change for this team yet.'
  );
</script>

<svelte:head><title>{team ? `Suggestions for ${teamTitle(team)}` : 'Suggestions'} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#if team === undefined || (team && !ss && !err)}
  <header class="ph" aria-busy="true"><p class="eyebrow">Suggestions</p><h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Opening the suggestions</span></h1></header>
  <div class="skrows" aria-hidden="true">{#each [0, 1, 2] as i (i)}<div><span class="skel" style="width:{[30, 24, 34][i]}%"></span><span class="skel" style="width:{[22, 28, 18][i]}%"></span></div>{/each}</div>
{:else if team === null}
  <MembersOnly {address} place="suggestions" />
{:else if err}
  <header class="ph"><p class="eyebrow">Suggestions</p><h1 class="h1">{err}</h1><p class="lede">Nothing was changed.</p><p class="act"><button class="btn go" onclick={() => turn++}>Try again</button></p></header>
  <Foot />
{:else if ss}
  <header class="ph">
    <p class="eyebrow">Suggestions · {teamTitle(team)}</p>
    <h1 class="h1">{head}</h1>
    <p class="lede">When a rule breaks, Mandate works out the change that brings it back and says exactly what to enter in Squads. {FIXED}</p>
  </header>
  {#if ss.length}
    <div class="kpis" style="--n:3">
      <div><span class="lab">Open</span><p class="v">{open}</p><p class="s">{open ? 'For a member to propose in Squads' : 'Nothing to propose'}</p></div>
      <div><span class="lab">Done</span><p class="v">{count('done')}</p><p class="s">Solana shows the change</p></div>
      <div><span class="lab">Dismissed</span><p class="v">{count('dismissed') - wd}</p><p class="s">By a member{wd ? `; ${wd} more withdrawn by Mandate after a closer look` : ''}</p></div>
    </div>
    <section class="sec">
      <header><h2 class="h2">Every suggestion</h2><span class="by">Open first, then newest</span></header>
      <ul class="rows sugg">
        {#each sorted as s (s.id)}
          <li class:wt={s.state === 'open'}>
            <span class="no"><b>Suggestion {s.id}</b><small>{ddt(s.created_at)}</small></span>
            <span class="what"><b>{s.title.replace(/\.?$/, '.')}</b><small>{s.why.reading}</small></span>
            <span class="stt"><Mark st={(MARK[s.state] ?? MARK.dismissed)[0]} word={withdrawn(s) ? 'Withdrawn' : (MARK[s.state] ?? MARK.dismissed)[1]} />{#if s.state !== 'open'}<small>{s.state_words}</small>{/if}</span>
            <a class="more" href={`${base}/suggestions/${s.id}`}>See it<Icon name="right" /></a>
          </li>
        {/each}
      </ul>
    </section>
  {:else}
    <p class="note first">A suggestion appears here when one of the team's rules breaks and the rules allow a change. Mandate holds no key: it cannot propose, sign or send anything.</p>
  {/if}
  <ChainProposals address={team.treasury.multisig} />
  <Foot />
{/if}

<style>
  .act { margin-top: 20px; display: flex; gap: 10px; flex-wrap: wrap; }
  .first { margin-top: 28px; }
  .sugg > li { display: grid; grid-template-columns: 150px 1fr 260px auto; gap: 8px 24px; align-items: start; padding: 18px 0; }
  .sugg > li.wt { background: var(--amber-wash); margin: 0 -12px; padding: 18px 12px; }
  .sugg small { display: block; color: var(--ink-3); font-size: 13.5px; margin-top: 3px; overflow-wrap: anywhere; }
  .sugg .no b { font-weight: 600; }
  .sugg .what b { font: 500 20px/1.25 var(--serif); display: block; }
  .sugg .what small { color: var(--ink-2); font-size: 14.5px; }
  .sugg .more { display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; }
  @media (max-width: 860px) {
    .sugg > li { grid-template-columns: 1fr; gap: 6px; }
  }
</style>
