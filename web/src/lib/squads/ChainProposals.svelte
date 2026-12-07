<!-- The proposals Mandate made in one Squads, as Solana has them: each with its state, its signatures and who signed,
     and "Open it in Squads". As the page itself for a member of a team nobody keeps yet; under Mandate's own list for a
     kept team. -->
<script lang="ts">
  import { ApiError } from '$lib/api';
  import { short } from '$lib/format';
  import { ddt } from '$lib/desk';
  import { getChainProposals, type ChainProposals, type ChainStatus } from './one';
  import type { St } from '$lib/kit/icons';
  import Mark from '$lib/kit/Mark.svelte';
  import Icon from '$lib/kit/Icon.svelte';

  let { address, main = false, agent = null }: { address: string; main?: boolean; agent?: string | null } = $props();
  const base = $derived(`/check/${encodeURIComponent(address)}`);
  let p = $state<ChainProposals | null>(null);
  let err = $state('');
  let turn = $state(0);
  $effect(() => {
    const a = address;
    void turn;
    p = null;
    err = '';
    getChainProposals(a).then((x) => a === address && (p = x), (e) => a === address && (err = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not read the proposals from Solana just now.'));
  });
  const MARK: Record<ChainStatus, St> = { waiting: 'out', draft: 'unknown', approved: 'holds', executed: 'holds', rejected: 'unknown', cancelled: 'unknown', stale: 'unknown' };
  const rows = $derived((p?.proposals ?? []).filter((x) => x.by_mandate));
  const who = (k: string) => (k === (p?.agent ?? agent) ? `${short(k)} (Mandate's key)` : short(k));
  const and = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);
</script>

{#if main}
  <header class="ph">
    <p class="eyebrow">Proposals · <span class="mono">{short(address)}</span></p>
    <h1 class="h1">{p ? p.sentence : err ? err.split(/(?<=\.)\s+/)[0] : 'Reading the proposals from Solana…'}</h1>
    <p class="lede">When a rule this team keeps breaks, Mandate works out a fix and proposes it in Squads. {p?.note ?? 'Mandate only ever proposes; a person approves in Squads.'}</p>
    {#if err}<p class="act"><button class="btn go" onclick={() => turn++}>Try again</button></p>{/if}
  </header>
  {#if p && p.mandate}
    <div class="kpis" style="--n:4">
      <div><span class="lab">Waiting</span><p class="v">{p.counts.waiting}</p></div>
      <div><span class="lab">Approved</span><p class="v">{p.counts.approved}</p></div>
      <div><span class="lab">Carried out</span><p class="v">{p.counts.executed}</p></div>
      <div><span class="lab">Rejected or cancelled</span><p class="v">{p.counts.rejected + p.counts.cancelled}</p></div>
    </div>
  {/if}
{/if}

{#if p && (rows.length || main)}
  <section class="sec">
    <header><h2 class="h2">{main ? 'Every proposal Mandate made' : 'In Squads, as Solana has them'}</h2><span class="by">What waits first, then newest</span></header>
    {#if rows.length}
      <ul class="rows chain">
        {#each rows as x (x.index)}
          <li class:wt={x.status === 'waiting'}>
            <span class="no"><b>Proposal {x.index}</b>{#if x.status_at}<small>{ddt(x.status_at)}</small>{/if}</span>
            <span class="what"><b>{x.what ? x.what + '.' : x.kind === 'config' ? 'A change to the team’s settings.' : 'A transaction from the treasury.'}</b>{#if x.creator}<small>Proposed by {who(x.creator)}</small>{/if}</span>
            <span class="stt"><Mark st={MARK[x.status]} word={x.status_words} /><small>{x.signatures_words}{x.approved.length ? `: ${and(x.approved.map(who))}` : ''}</small>{#if x.rejected.length}<small>Rejected by {and(x.rejected.map(who))}</small>{/if}</span>
            <span class="go">
              <a class="more" href={x.squads_url} target="_blank" rel="noopener noreferrer">Open it in Squads<Icon name="out" /></a>
              {#if x.number != null}<a class="more" href={`${base}/fix/${x.number}`}>Open<Icon name="right" /></a>{/if}
            </span>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="muted pad">Mandate has made no proposals in this Squads. A proposal appears here when a rule this team keeps breaks and the rules allow a fix.</p>
    {/if}
    <p class="fixed-line fx">{p.note}</p>
    <p class="note">{p.closed_note}</p>
  </section>
{/if}

<style>
  .act { margin-top: 20px; display: flex; gap: 10px; flex-wrap: wrap; }
  .pad { padding: 16px 0 4px; }
  .fx { margin-top: 18px; }
  .chain > li { grid-template-columns: 150px minmax(0, 1fr) 240px auto; gap: 8px 24px; align-items: start; padding: 18px 0; }
  .chain > li.wt { background: var(--amber-wash); margin: 0 -12px; padding: 18px 12px; }
  .chain small { display: block; color: var(--ink-3); font-size: 13.5px; margin-top: 3px; }
  .chain .no b { font-weight: 600; }
  .chain .what b { font: 500 20px/1.25 var(--serif); display: block; }
  .go { display: flex; flex-direction: column; gap: 6px; align-items: flex-end; }
  .more { display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; }
  @media (max-width: 860px) {
    .chain > li { grid-template-columns: 1fr; gap: 6px; }
    .go { align-items: flex-start; }
  }
</style>
