<!-- Activity of one Squads, read from Solana, for every visitor: a vault's transactions of the last 90 days.
     They show newest first, 40 at a time. Each says what came in, went out or was swapped.
     A transaction through Squads also shows the proposal, its proposer and its signers.
     A Squads with more than one vault has a vault picker. -->
<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { ApiError } from '$lib/api';
  import { short } from '$lib/format';
  import { ddt, dd } from '$lib/desk';
  import { getActivity, type ActItem, type ActKind, type ActPage } from '$lib/squads/one';
  import type { St } from '$lib/kit/icons';
  import Mark from '$lib/kit/Mark.svelte';
  import Icon from '$lib/kit/Icon.svelte';
  import Foot from '$lib/kit/Foot.svelte';

  const address = $derived((page.params.address ?? '').trim());
  const vault = $derived(Math.max(0, Number(page.url.searchParams.get('vault') ?? 0) || 0));
  let first = $state<ActPage | null>(null);
  let items = $state<ActItem[]>([]);
  let next = $state<string | null>(null);
  let backTo = $state<string | null>(null);
  let counts = $state<Record<ActKind, number>>({ in: 0, out: 0, swap: 0, failed: 0, other: 0 });
  let missed = $state('');
  let err = $state('');
  let more = $state('');
  let busy = $state(false);
  let turn = $state(0);
  function take(p: ActPage) {
    items = [...items, ...p.items];
    next = p.next;
    backTo = p.read_back_to ?? backTo;
    for (const k of ['in', 'out', 'swap', 'failed', 'other'] as ActKind[]) counts[k] += p.counts[k] ?? 0;
    if (p.missed_words) missed = p.missed_words;
  }
  $effect(() => {
    const a = address, vi = vault;
    void turn;
    first = null;
    items = [];
    next = null;
    backTo = null;
    counts = { in: 0, out: 0, swap: 0, failed: 0, other: 0 };
    missed = '';
    err = '';
    more = '';
    getActivity(a, vi).then((p) => {
      if (a !== address || vi !== vault) return;
      first = p;
      take(p);
    }, (e) => a === address && (err = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not read this vault from Solana just now.'));
  });
  async function older() {
    if (!next || busy) return;
    busy = true;
    more = '';
    try {
      take(await getActivity(address, vault, next));
    } catch (e) {
      more = e instanceof ApiError && e.sentence ? e.sentence : 'Mandate could not read older transactions just now. Try again in a minute.';
    } finally {
      busy = false;
    }
  }
  const MARK: Record<ActKind, [St, string]> = { in: ['holds', 'In'], out: ['out', 'Out'], swap: ['holds', 'Swap'], failed: ['unknown', 'Failed'], other: ['unknown', 'Other'] };
  const n = $derived(counts.in + counts.out + counts.swap + counts.failed + counts.other);
  const parts = $derived(
    [counts.in && `${counts.in} coming in`, counts.out && `${counts.out} going out`, counts.swap && `${counts.swap} ${counts.swap === 1 ? 'swap' : 'swaps'}`, counts.failed && `${counts.failed} that failed`, counts.other && `${counts.other} that moved no coins`].filter(Boolean) as string[]
  );
  const and = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);
  const when = $derived(!next ? 'In 90 days' : `Since ${dd(backTo)}`);
  const txs = (k: number) => `${k} ${k === 1 ? 'transaction' : 'transactions'}`;
  const head = $derived(!first ? '' : !n ? 'No transactions in 90 days.' : counts.other === n ? `${when}, ${txs(n)}, and none moved coins.` : `${when}, ${txs(n)}: ${and(parts)}.`);
  // One proposal carried out in several transactions that move no coins reads as one row, with the count.
  type Row = { it: ActItem; n: number; first: string };
  const plain = (it: ActItem) => !it.failed && it.kind === 'other' && !it.moves.length && it.proposal != null;
  const rows = $derived.by(() => {
    const out: Row[] = [];
    for (const it of items) {
      const last = out[out.length - 1];
      if (last && plain(it) && plain(last.it) && last.it.proposal?.index === it.proposal?.index) ((last.n += 1), (last.first = it.at));
      else out.push({ it, n: 1, first: it.at });
    }
    return out;
  });
  const pick = (i: number) => goto(`?vault=${i}`, { replaceState: true, noScroll: true, keepFocus: true });
</script>

<svelte:head><title>Activity of {short(address)} · Mandate</title><meta name="robots" content="noindex, nofollow" /></svelte:head>

{#if err}
  <header class="ph"><p class="eyebrow">Activity · <span class="mono">{short(address)}</span></p><h1 class="h1">{err.split(/(?<=\.)\s+/)[0]}</h1><p class="lede">Nothing was changed.</p><p class="act"><button class="btn go" onclick={() => turn++}>Try again</button></p></header>
  <Foot />
{:else if !first}
  <header class="ph" aria-busy="true"><p class="eyebrow">Activity · <span class="mono">{short(address)}</span></p><h1 class="h1"><span class="skel h" aria-hidden="true"></span><span class="vh">Reading the transactions</span></h1><p class="lede">Reading this vault's transactions from Solana…</p></header>
  <div class="skrows" aria-hidden="true">{#each [0, 1, 2, 3] as i (i)}<div><span class="skel" style="width:{[18, 24, 15, 21][i]}%"></span><span class="skel" style="width:{[42, 35, 48, 30][i]}%"></span></div>{/each}</div>
{:else}
  <header class="ph">
    <p class="eyebrow">Activity · {first.vaults.find((x) => x.index === first?.vault_index)?.name ?? 'Vault'} · <span class="mono">{short(first.vault)}</span></p>
    <h1 class="h1">{head}</h1>
    <p class="lede">What came into this vault and went out of it, read from Solana. A transaction carried out through Squads says which proposal it was, who proposed it and who signed.</p>
  </header>
  {#if first.vaults.length > 1}
    <div class="chips" role="group" aria-label="Vault">{#each first.vaults as x (x.index)}<button class="chip" aria-pressed={x.index === vault} onclick={() => pick(x.index)}>{x.name}</button>{/each}</div>
  {/if}
  <section class="sec">
    <header><h2 class="h2">Transactions</h2><span class="by">Newest first · times in UTC</span></header>
    {#if items.length}
      <ul class="rows acts">
        {#each rows as { it, n: k, first: from } (it.signature)}
          <li>
            <span class="t">{ddt(it.at)}{#if k > 1 && ddt(from) !== ddt(it.at)}<small>from {ddt(from)}</small>{/if}</span>
            <span>{#if it.failed}<Mark st="unknown" word="Failed" />{:else}<Mark st={MARK[it.kind][0]} word={MARK[it.kind][1]} />{/if}</span>
            <span class="w"><b>{k > 1 ? `${k} transactions. No coins moved in or out of this vault.` : it.words}</b>{#if it.proposal}<small>{it.proposal.words}</small>{/if}</span>
            <a class="more" href={it.explorer} target="_blank" rel="noopener noreferrer">{k > 1 ? 'See the newest on Solana' : 'See it on Solana'}<Icon name="out" /></a>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="muted pad">No transactions in 90 days.</p>
    {/if}
    {#if missed}<p class="note">{missed}</p>{/if}
    {#if next}
      <p class="act"><button class="btn" disabled={busy} onclick={older}>{busy ? 'Reading…' : 'Show older'}</button><span class="note">Read back to {dd(backTo)}.</span></p>
      {#if more}<p class="err" role="alert">{more}</p>{/if}
    {:else if items.length}
      <p class="note">That is every transaction of the last 90 days.</p>
    {/if}
  </section>
  <Foot />
{/if}

<style>
  .act { margin-top: 20px; display: flex; gap: 12px; flex-wrap: wrap; align-items: center; }
  .act .note { margin-top: 0; }
  .pad { padding: 16px 0 4px; }
  .chips { margin-top: 24px; display: flex; gap: 8px; flex-wrap: wrap; }
  .acts > li { grid-template-columns: 150px 110px minmax(0, 1fr) auto; align-items: start; padding: 16px 0; }
  .t { color: var(--ink-2); font-size: 14px; }
  .t small { display: block; color: var(--ink-3); font-size: 13px; margin-top: 2px; }
  .w b { font: 500 18px/1.35 var(--serif); display: block; overflow-wrap: anywhere; }
  .w small { display: block; color: var(--ink-2); font-size: 14px; margin-top: 4px; overflow-wrap: anywhere; }
  .more { display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; font-size: 14px; }
  @media (max-width: 860px) {
    .acts > li { grid-template-columns: 1fr; gap: 4px; }
  }
</style>
