<!-- The team's own proposals in Squads, read-only from Solana. Each shows its state, signatures, signers and "Open it in Squads".
     For a kept team, the list is under the suggestions.
     With main, it is the history part of the Suggestions page, for a team that Mandate keeps no rules for.
     Mandate made none of these proposals, because it holds no key. -->
<script lang="ts">
  import { ApiError } from '$lib/api';
  import { short } from '$lib/format';
  import { ddt } from '$lib/desk';
  import { getChainProposals, type ChainProposals, type ChainStatus } from './one';
  import type { St } from '$lib/kit/icons';
  import Mark from '$lib/kit/Mark.svelte';
  import Icon from '$lib/kit/Icon.svelte';

  let { address }: { address: string } = $props();
  let p = $state<ChainProposals | null>(null);
  let err = $state('');
  let turn = $state(0);
  // A long history opens at the newest 20, waiting ones first as Solana returns them.
  const FIRST = 20;
  let all = $state(false);
  const shown = $derived(p ? (all ? p.proposals : p.proposals.slice(0, FIRST)) : []);
  $effect(() => {
    const a = address;
    void turn;
    p = null;
    err = '';
    all = false;
    getChainProposals(a).then((x) => a === address && (p = x), (e) => a === address && (err = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not read the proposals from Solana just now.'));
  });
  const MARK: Record<ChainStatus, St> = { waiting: 'out', draft: 'unknown', approved: 'holds', executed: 'holds', rejected: 'unknown', cancelled: 'unknown', stale: 'unknown' };
  const and = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);
</script>

<section class="sec">
  <header><h2 class="h2">The team's proposals in Squads</h2><span class="by">{p ? p.sentence : 'Read from Solana'}</span></header>
  {#if err}
    <p class="muted pad">{err} <button class="btn sm" onclick={() => turn++}>Try again</button></p>
  {:else if !p}
    <p class="muted pad">Reading the proposals from Solana…</p>
  {:else if p.proposals.length}
    <ul class="rows chain">
      {#each shown as x (x.index)}
        <li class:wt={x.status === 'waiting'}>
          <span class="no"><b>Proposal {x.index}</b>{#if x.status_at}<small>{ddt(x.status_at)}</small>{/if}</span>
          <span class="what"><b>{x.kind === 'config' ? 'A change to the team’s settings.' : 'A transaction from the treasury.'}</b>{#if x.creator}<small>Proposed by {short(x.creator)}</small>{/if}</span>
          <span class="stt"><Mark st={MARK[x.status]} word={x.status_words} /><small>{x.signatures_words}{x.approved.length ? `: ${and(x.approved.map(short))}` : ''}</small>{#if x.rejected.length}<small>Rejected by {and(x.rejected.map(short))}</small>{/if}{#if x.threshold_note}<small class="tn">{x.threshold_note}</small>{/if}</span>
          <a class="more" href={x.squads_url} target="_blank" rel="noopener noreferrer">Open it in Squads<Icon name="out" /></a>
        </li>
      {/each}
    </ul>
    {#if p.proposals.length > shown.length}<p class="act"><button class="btn" onclick={() => (all = true)}>Show all {p.proposals.length} proposals</button></p>{/if}
    <p class="note">{p.note} {p.closed_note}</p>
  {:else}
    <p class="muted pad">{p.note} {p.closed_note}</p>
  {/if}
</section>

<style>
  .pad { padding: 16px 0 4px; }
  .act { margin-top: 16px; }
  .chain > li { grid-template-columns: 150px minmax(0, 1fr) 240px auto; gap: 8px 24px; align-items: start; padding: 18px 0; }
  .chain > li.wt { background: var(--amber-wash); margin: 0 -12px; padding: 18px 12px; }
  .chain small { display: block; color: var(--ink-3); font-size: 13.5px; margin-top: 3px; }
  .chain .no b { font-weight: 600; }
  .chain small.tn { color: var(--ink-2); }
  .chain :global(.mk) { white-space: normal; }
  .chain .what b { font: 500 20px/1.25 var(--serif); display: block; }
  .more { display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; }
  @media (max-width: 860px) {
    .chain > li { grid-template-columns: minmax(0, 1fr); gap: 6px; }
  }
</style>
