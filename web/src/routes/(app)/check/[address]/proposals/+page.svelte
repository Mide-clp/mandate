<!-- Proposals of one team: every proposal Mandate worked out and how it ended, what waits first, then newest. Read by
     the team's members. Each row opens the whole proposal. -->
<script lang="ts">
  import { page } from '$app/state';
  import { app } from '$lib/state/app.svelte';
  import { FIXED, getPolicy, getProposals, say, teamAt, teamTitle, type TeamAt } from '$lib/squads/team';
  import { ddt } from '$lib/desk';
  import { plural, short } from '$lib/format';
  import type { Line, Proposal } from '$lib/types';
  import type { St } from '$lib/kit/icons';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  const address = $derived((page.params.address ?? '').trim());
  const base = $derived(`/check/${encodeURIComponent(address)}`);
  let team = $state<TeamAt | null | undefined>(undefined);
  // a time Mandate proposed nothing is a row too: it has no number, so it is known by its check (run_id)
  type Row = Proposal & { why?: { kind: string; line: string; rule_number?: number | null } | null; ended_at?: string | null };
  let ps = $state<Row[] | null>(null);
  let lines = $state<Line[]>([]);
  let err = $state('');
  let turn = $state(0);
  $effect(() => {
    const a = address;
    void app.wallet;
    void app.me?.teams?.length;
    void turn;
    team = undefined;
    ps = null;
    err = '';
    teamAt(a).then(async (t) => {
      if (a !== address) return;
      team = t;
      if (!t) return;
      getPolicy(t.id).then((p) => a === address && (lines = p.lines), () => {});
      try {
        const x = await getProposals(t.id);
        if (a === address) ps = x;
      } catch {
        if (a === address) err = 'Mandate could not read the proposals just now.';
      }
    }, () => a === address && (team = null));
  });

  type Kind = 'waiting' | 'done' | 'left' | 'stopped' | 'nothing';
  // the core's stamp says where a proposal stands; an older answer carries only its status
  const BY: Record<string, Kind> = { drafted: 'waiting', proposed: 'waiting', filed: 'waiting', approved: 'waiting', executed: 'done', rejected: 'left', cancelled: 'left', expired: 'left', not_filed: 'stopped', held: 'stopped', failed: 'stopped', guard_failed: 'stopped', nothing: 'nothing' };
  const kind = (p: Row): Kind => BY[p.stamp] ?? BY[p.status] ?? 'left';
  const WORD: Record<Kind, [St, string]> = { waiting: ['out', 'Waiting for signers'], done: ['holds', 'Approved and carried out'], left: ['unknown', 'Left by your signers'], stopped: ['unknown', 'Stopped before proposing'], nothing: ['unknown', 'Proposed nothing'] };
  const END: Record<string, string> = { expired: 'It ran out of time with too few signatures.', rejected: 'Your signers rejected it in Squads.', cancelled: 'It was cancelled.', approved: 'Approved; a signer can now carry it out in Squads.' };
  const sorted = $derived([...(ps ?? [])].sort((a, b) => Number(kind(b) === 'waiting') - Number(kind(a) === 'waiting') || b.created_at.localeCompare(a.created_at)));
  const count = (k: Kind) => (ps ?? []).filter((p) => kind(p) === k).length;
  const proposed = $derived((ps ?? []).filter((p) => kind(p) !== 'stopped' && kind(p) !== 'nothing').length);
  const waiting = $derived(count('waiting'));
  const head = $derived(
    !ps ? '' : waiting === 1 ? 'One proposal is waiting for your signers.' : waiting ? `${waiting} proposals are waiting for your signers.` : ps.length ? 'Nothing is waiting for your signers.' : 'Mandate has proposed nothing for this team yet.'
  );
</script>

<svelte:head><title>{team ? `Proposals of ${teamTitle(team)}` : 'Proposals'} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#if team === undefined || (team && !ps && !err)}
  <header class="ph" aria-busy="true"><p class="eyebrow">Proposals</p><h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Opening the proposals</span></h1></header>
  <div class="skrows" aria-hidden="true">{#each [0, 1, 2] as i (i)}<div><span class="skel" style="width:{[30, 24, 34][i]}%"></span><span class="skel" style="width:{[22, 28, 18][i]}%"></span></div>{/each}</div>
{:else if team === null}
  <header class="ph">
    <p class="eyebrow"><a href={base}>Squads</a> · Proposals · <span class="mono">{short(address)}</span></p>
    <h1 class="h1">{app.signedIn ? 'This wallet cannot read proposals for this Squads.' : 'A member of this Squads signs in to read its proposals.'}</h1>
    <p class="lede">Proposals are read by the team's members. Anyone can read the check-up.</p>
    <p class="act">{#if !app.signedIn}<button class="btn go" onclick={() => app.openSignIn()}>Sign in with your wallet</button>{/if}<a class="btn" href={base}>Open the check-up</a></p>
  </header>
  <Foot />
{:else if err}
  <header class="ph"><p class="eyebrow">Proposals</p><h1 class="h1">{err}</h1><p class="lede">Nothing was changed.</p><p class="act"><button class="btn go" onclick={() => turn++}>Try again</button></p></header>
  <Foot />
{:else if ps}
  <header class="ph">
    <p class="eyebrow">Proposals · {teamTitle(team)}</p>
    <h1 class="h1">{head}</h1>
    <p class="lede">When a rule breaks, Mandate works out a fix and proposes it in Squads. {FIXED}</p>
  </header>
  {#if ps.length}
    <div class="kpis" style="--n:3">
      <div><span class="lab">Waiting</span><p class="v">{waiting}</p><p class="s">{waiting ? 'For your signers, in Squads' : 'Nothing to sign'}</p></div>
      <div><span class="lab">Approved and carried out</span><p class="v">{count('done')} <small>of {proposed} proposed</small></p></div>
      <div><span class="lab">Left by your signers</span><p class="v">{count('left')}</p>{#if count('stopped') + count('nothing')}<p class="s">{plural(count('stopped') + count('nothing'), 'time', 'times')} Mandate proposed nothing</p>{/if}</div>
    </div>
    <section class="sec">
      <header><h2 class="h2">Every proposal</h2><span class="by">What waits first, then newest</span></header>
      <ul class="rows props">
        {#each sorted as p (p.id ?? `check-${p.run_id}`)}
          {@const k = kind(p)}
          <li class:wt={k === 'waiting'}>
            <span class="no"><b>{k === 'nothing' ? 'A check' : `Proposal ${p.id}`}</b><small>{ddt(p.created_at)}</small></span>
            <span class="what"><b>{say(p.title, lines).replace(/\.?$/, '.')}</b>{#if p.why?.line}<small>{say(p.why.line, lines)}</small>{/if}{#if p.sentence && p.sentence !== p.why?.line}<small>{say(p.sentence, lines)}</small>{/if}</span>
            <span class="stt"><Mark st={WORD[k][0]} word={WORD[k][1]} />{#if k === 'waiting' || k === 'done'}<small>{Math.min(p.approvals, p.threshold || p.approvals)} of {p.threshold} signatures</small>{/if}{#if END[p.stamp] ?? END[p.status]}<small>{END[p.stamp] ?? END[p.status]}</small>{/if}{#if p.ended_at}<small>Ended {ddt(p.ended_at)}</small>{/if}</span>
            {#if k !== 'nothing'}<a class="more" href={`${base}/fix/${p.id}`}>Open<Icon name="right" /></a>{:else}<span></span>{/if}
          </li>
        {/each}
      </ul>
      <p class="note">A proposal comes from a broken rule. Mandate's key can only propose in Squads; it cannot sign or move money. If nobody signs, nothing moves.</p>
    </section>
  {:else}
    <p class="note first">A proposal appears here when one of the team's rules is broken and the rules allow a fix. Mandate's key can only propose in Squads; it cannot sign or move money. If nobody signs, nothing moves.</p>
  {/if}
  <Foot />
{/if}

<style>
  .act { margin-top: 20px; display: flex; gap: 10px; flex-wrap: wrap; }
  .first { margin-top: 28px; }
  .props > li { display: grid; grid-template-columns: 150px 1fr 230px auto; gap: 8px 24px; align-items: start; padding: 18px 0; }
  .props > li.wt { background: var(--amber-wash); margin: 0 -12px; padding: 18px 12px; }
  .props small { display: block; color: var(--ink-3); font-size: 13.5px; margin-top: 3px; }
  .props .no b { font-weight: 600; }
  .props .what b { font: 500 20px/1.25 var(--serif); display: block; }
  .props .what small { color: var(--ink-2); font-size: 14.5px; }
  .props .more { display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; }
  @media (max-width: 860px) {
    .props > li { grid-template-columns: 1fr; gap: 6px; }
  }
</style>
