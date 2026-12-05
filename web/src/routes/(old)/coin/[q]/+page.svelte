<!-- The call, /coin/{id}: the call card, the case for and the case against (every claim cites its facts by number),
     the facts those claims rest on, what would prove it wrong, and what changed since yesterday's check. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { getCoinView } from '$lib/coinpage/view.svelte';
  import CondTable from '$lib/coinpage/CondTable.svelte';
  import Changes from '$lib/coinpage/Changes.svelte';
  import { dd, ddt, rightIf, saidLower, NEVER_TRADES, type Claim } from '$lib/desk';

  const v = getCoinView();
  const d = $derived(v.d!);
  const sym = $derived(d.symbol || d.mint.slice(0, 4));
  const note = $derived(d.note!);
  const call = $derived(note.call);
  const facts = $derived(new Map(d.facts.map((f) => [f.n, f])));
  const cited = $derived([...new Set([...note.case_for, ...note.case_against].flatMap((c) => c.facts))].sort((a, b) => a - b));
  const hour = $derived(String(d.check_hour ?? 11).padStart(2, '0') + ':00 UTC');
  const pers = $derived([...new Set(d.conditions.filter((c) => c.kind === 'counted').map((c) => c.persistence))].sort());
  const rule = $derived.by(() => {
    if (!pers.length) return '';
    if (pers.length === 1 && pers[0] === 1) return 'A condition is broken at the first check outside its limit.';
    const ps = pers.filter((p) => p > 1);
    return `A condition is broken only after ${ps.length > 1 ? `${ps.slice(0, -1).join(', ')} or ${ps[ps.length - 1]}` : ps[0]} checks in a row outside its limit.`;
  });
  const open = (n: number) => (v.panel = { kind: 'fact', n });
  const on = (n: number) => v.panel?.kind === 'fact' && v.panel.n === n;
</script>

{#snippet claims(cs: Claim[])}
  <ul class="claims">
    {#each cs as c, i (i)}
      <li>{c.text} {#each c.facts as n (n)}<button class="cite" aria-pressed={on(n)} aria-label="Fact {n}: {facts.get(n)?.label ?? ''}" onclick={() => open(n)}>{n}</button>{/each}</li>
    {/each}
  </ul>
{/snippet}

{#if call}
  <section class="sheet call" class:off={!call.stands} aria-label="The call">
    <div><span class="lab">The call</span><p class="said">Over the next 7 days: {saidLower(call)}</p>
      <p class="by">{rightIf(sym, call)} Mandate checks it on {dd(call.due_at)}, whatever happens to the conditions.{#if !call.stands && call.off_since} <b>The call no longer stands since {dd(call.off_since)}.</b>{/if}</p>
      {#if call.result}<p class="by"><b>{call.result.right ? 'Right' : 'Wrong'}.</b> {call.result.words}.</p>{/if}
    </div>
    <div class="sure"><span class="big">{call.confidence} of 100</span><small>How sure Mandate is{#if call.confidence_before != null}. It was {call.confidence_before} before the second pass argued against it.{/if}</small></div>
  </section>
{/if}

<div class="below"><div class="two4">
  <section class="sheet" aria-label="The case for"><div class="bar"><span>The case for</span></div>{@render claims(note.case_for)}</section>
  <section class="sheet" aria-label="The case against"><div class="bar"><span>The case against</span><span class="who">Written by a second pass told to disagree</span></div>{@render claims(note.case_against)}</section>
</div>
{#if cited.length}
  <section class="sheet" aria-label="The facts these claims rest on" style="margin-top:var(--s4)">
    <div class="bar"><span>The facts these claims rest on</span><a href={`${v.base}/facts`} style="padding-right:10px">See all {d.facts.length} facts</a></div>
    <div class="srcs">
      {#each cited as n (n)}
        {@const f = facts.get(n)}
        {#if f}<button aria-pressed={on(n)} onclick={() => open(n)}><span class="cite plain">{n}</span><span><b>{f.label}{f.label.endsWith('?') ? '' : ':'} {f.display}</b><small>{f.source} · {ddt(f.as_of).replace(' UTC', '')}</small></span></button>{/if}
      {/each}
    </div>
    <p class="note3">Every claim cites a numbered fact. A claim with no fact behind it is taken out before the note is kept.</p>
  </section>
{/if}
</div>

<div class="below"><section class="sheet" aria-label="What would prove it wrong">
  <div class="bar"><span>What would prove it wrong</span><a href={`${v.base}/conditions`} style="padding-right:10px">See each condition over time</a></div>
  <CondTable />
  <p class="note3">{#if d.last_check_at}Checked once a day from {hour}; last on {ddt(d.last_check_at)}.{:else}The first daily check is tomorrow from {hour}.{/if} {rule} {NEVER_TRADES}</p>
</section></div>

<div class="below"><section class="sheet" aria-label="Changed since yesterday">
  <div class="bar"><span>Changed since yesterday</span>{#if d.last_check_at}<span class="who">{dd(d.last_check_at)}</span>{/if}</div>
  {#if d.changed.length}
    <Changes rows={d.changed} coin={false} onopen={(c) => goto(`${v.base}/conditions/${c.condition}`, { noScroll: true })} />
  {:else}
    <p class="muted" style="padding:14px 18px;margin:0">Nothing has changed since yesterday's check.</p>
  {/if}
</section></div>
