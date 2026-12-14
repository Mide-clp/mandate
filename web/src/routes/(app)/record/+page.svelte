<!-- Record: Mandate's calls on the coins of the wallet in view, newest first. The wallet is signed in or entered.
     Each call is checked after 7 days, right or wrong. Nobody sees a note on a coin they did not bring.
     With no wallet in view, the page shows the two ways in.
     One line, with no coin named, gives the result of all Mandate's calls and the method of the grade. -->
<script lang="ts">
  import WhoseLine from '$lib/kit/WhoseLine.svelte';
  import Credit from '$lib/research/Credit.svelte';
  import { ApiError } from '$lib/api';
  import { view } from '$lib/state/view.svelte';
  import { short, price, hhmm, longDay } from '$lib/format';
  import { dd, ddy } from '$lib/desk';
  import { getRecord, getProof, type Proof, type RecordOut, type RecordRow } from '$lib/record';
  import Mark from '$lib/kit/Mark.svelte';
  import Lookup from '$lib/kit/Lookup.svelte';
  import { app } from '$lib/state/app.svelte';
  import Cell from '$lib/kit/Cell.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  import SourceSaid from '$lib/kit/SourceSaid.svelte';
  import type { St } from '$lib/kit/icons';

  let r = $state<RecordOut | null>(null);
  let err = $state('');
  let all = $state<Proof | null>(null); // Mandate's calls overall, no coin named
  let f = $state('all');
  let shown = $state(20);
  let sel = $state<number | null>(null);
  let stored = $state<string | null>(null);
  getProof().then((x) => (all = x), () => {});
  $effect(() => {
    const a = view.address;
    r = null;
    err = '';
    if (a) getRecord(a).then((x) => view.address === a && (r = x), (e) => view.address === a && (err = e instanceof ApiError && e.sentence ? e.sentence : 'Try again in a minute.'));
  });
  // All Mandate's calls, as one line with no coin named. A rate shows only after 10 graded calls.
  const overall = $derived.by(() => {
    if (!all || typeof all.graded !== 'number') return '';
    if (all.line) return all.line; // core's own line, so the page and the answer never differ
    const since = all.since ? ` since ${dd(all.since)}` : '';
    const min = all.min || 10;
    const rt = all.rate && all.rate.value != null && all.graded >= min ? all.rate : null;
    if (!all.graded) return `Mandate's calls${since}: none graded yet.${all.first_grade_on ? ` The first are graded on ${dd(all.first_grade_on)}.` : ''}`;
    if (!rt) return `Mandate's calls${since}: ${all.graded} graded, ${all.right} right. A share appears once ${min} are graded.`;
    return `Mandate's calls${since}: ${all.graded} graded, ${pc(rt.value)} right (likely ${pc(rt.lo)} to ${pc(rt.hi)}).`;
  });

  // The gap between the two 7-day changes, in percentage points, written as %: "6.2% ahead of SOL".
  const vs = (v: number, b: string) => (Math.abs(v) < 0.05 ? `level with ${b}` : `${Math.abs(v).toFixed(1)}% ${v > 0 ? 'ahead of' : 'behind'} ${b}`);
  const pc = (x: number | null | undefined) => (x == null ? '' : Math.round(x * 100) + '%');
  const C = $derived(r?.counts);
  const empty = $derived(!!r && !r.notes.length && !r.counts.notes);
  const rate = $derived(r && r.rate_state === 'rate' && r.rate.value != null ? r.rate : null);
  const next = $derived(r?.next_check_on ? dd(r.next_check_on) : '');
  const these = $derived(view.mine ? 'your coins' : 'the coins in this wallet');
  const head = $derived.by(() => {
    if (!r || !C) return '';
    if (empty) return 'No calls yet. The Record starts with the first note.';
    if (rate) return `Mandate was right on ${C.right} of its ${C.graded} calls on ${these} that are a week old.`;
    if (C.graded) return `Mandate was right on ${C.right} of its ${C.graded} ${C.graded === 1 ? 'call' : 'calls'} on ${these} that ${C.graded === 1 ? 'is' : 'are'} a week old.`;
    return `Mandate has written ${C.notes} ${C.notes === 1 ? 'note' : 'notes'} on ${these}. None is a week old yet.`;
  });
  const sub = $derived.by(() => {
    if (!r || !C) return '';
    if (empty) return 'Each note makes one call for 7 days against SOL. First results 7 days after the first note.';
    if (rate) return `That is ${pc(rate.value)}, and the true rate is likely between ${pc(rate.lo)} and ${pc(rate.hi)}. One week of one market proves little, so the page keeps counting.`;
    if (C.graded) return `That is too few to go by. A rate appears once ${r.rate.min} calls are a week old.${next ? ` The next calls are checked on ${next}.` : ''}`;
    return next ? `The first calls are checked on ${next}, 7 days after they were written.` : 'Each call is checked 7 days after it was written.';
  });
  const thirty = $derived(r?.recording_since ? ddy(new Date(Date.parse(r.recording_since) + 30 * 86400000).toISOString()) : '');

  const F = $derived.by(() => {
    const m: [string, string, (x: RecordRow) => boolean][] = [['all', 'All', () => true]];
    m.push(['right', 'Right', (x) => !!x.after_7_days?.right], ['wrong', 'Wrong', (x) => !!x.after_7_days && !x.after_7_days.right], ['broken', 'A condition broken', (x) => x.conditions.broken > 0]);
    return m;
  });
  const cur = $derived(F.find((x) => x[0] === f) ?? F[0]);
  const list = $derived(r ? r.notes.filter(cur[2]) : []);
  const cells = (x: RecordRow): St[] => {
    const s = x.conditions;
    return [...Array(s.broken).fill('broken'), ...Array(s.close).fill('out'), ...Array(s.unknown).fill('unknown'), ...Array(Math.max(0, s.within)).fill('holds')];
  };
  /** A call whose 7 days have passed and whose result is not in yet. */
  const weekOver = (x: RecordRow) => !x.after_7_days && Date.parse(x.written_at) + 7 * 86400000 <= Date.now();
  const bench = (x: RecordRow) => (x.call?.benchmark === 'BTC' ? 'Bitcoin' : x.call?.benchmark || 'SOL');

  // Each checked call is a dot: the coin's end against its benchmark, and if the call was right.
  const W = 1176, H = 150, L = 8, mid = H - 34;
  const xs = (v: number) => L + ((Math.max(-15, Math.min(15, v)) + 15) / 30) * (W - 2 * L);
  const dots = $derived.by(() => {
    const col: Record<number, number> = {};
    return (r?.plot ?? []).slice().sort((a, b) => a.e7 - b.e7).map((x) => {
      const bx = Math.round(xs(x.e7) / 11);
      col[bx] = (col[bx] || 0) + 1;
      return { ...x, cx: bx * 11, cy: mid - 8 - (col[bx] - 1) * 11 };
    });
  });
  const TICKS = [-15, -10, -5, 0, 5, 10, 15];
</script>

<svelte:head><title>Record · Mandate</title></svelte:head>
{#if !view.address}
  <header class="ph">
    <p class="eyebrow">Record</p>
    <h1 class="h1">Your record is every call Mandate made on your coins.</h1>
    <p class="lede">Sign in with your wallet, or enter a wallet address, a coin's address or a coin's name. Each call is checked 7 days after it was written, right or wrong.</p>
    <div class="alook"><Lookup big /></div>
    {#if !app.signedIn}<p class="asi"><button class="btn" onclick={() => app.openSignIn()}>Sign in with your wallet</button></p>{/if}
  </header>
  {@render proof()}
  <Foot />
{:else if err}
  <WhoseLine before="Calls on the coins in" />
  <header class="ph"><p class="eyebrow">Record</p><h1 class="h1">Mandate could not open the Record just now.</h1><p class="lede">{err}</p></header><Foot />
{:else if !r || !C}
  <p class="wait">Opening the Record…</p>
{:else}
  <WhoseLine before="Calls on the coins in" />
  <header class="ph"><p class="eyebrow">Record · {view.mine ? 'your coins' : "this wallet's coins"}, checked after 7 days</p><h1 class="h1">{head}</h1><p class="lede">{sub}</p></header>
  {#if empty}
    <section class="sec">
      <header><h2 class="h2">How a call is checked</h2></header>
      <p class="prose how">Each note says how a coin's price will move over the next 7 days next to SOL's move: more than 5% ahead, more than 5% behind, or within 5% of it, up or down. If SOL rises 8% and the coin rises 12%, the coin ends 4% ahead, which is within 5%. Seven days later Mandate compares the two prices on CoinGecko. SOL's own call is against Bitcoin.</p>
    </section>
    <Foot />
  {:else}
    <div class="kpis" style="--n:4">
      <div><span class="lab">Notes on {view.mine ? 'your coins' : 'these coins'}</span><p class="v">{C.notes}</p><p class="s">{r.written_by_day.filter((x) => x.notes).slice(-4).map((x) => `${x.notes} on ${dd(x.day)}`).join(', ')}</p></div>
      <div><span class="lab">Right after 7 days</span><p class="v">{#if C.graded}{C.right} <small>of {C.graded}</small>{:else}<small>{next ? `From ${next}` : 'Not yet'}</small>{/if}</p><p class="s">{rate ? `${pc(rate.value)}, likely ${pc(rate.lo)} to ${pc(rate.hi)}` : C.graded ? `A rate appears at ${r.rate.min} calls` : 'No call is a week old yet'}</p></div>
      <div><span class="lab">Conditions written</span><p class="v">{C.conditions}</p><p class="s">{C.broken_this_week} {C.broken_this_week === 1 ? 'has' : 'have'} broken this week</p></div>
      <div><span class="lab">30-day results</span><p class="v"><small>{thirty ? `From ${thirty}` : 'Not yet'}</small></p><p class="s">No note can be 30 days old before then</p></div>
    </div>
    {#if dots.length}
      <section class="sec">
        <header><h2 class="h2">Where each checked call ended</h2><span class="by">One dot a call · how far its 7-day move ended from the move of the coin it is compared with</span></header>
        <div class="plot">
          <svg viewBox="0 0 {W} {H}" role="img" aria-label="{dots.length} calls: {C.right} right, {dots.length - C.right} wrong, placed by how far the coin ended from the coin it is compared with">
            <rect x={xs(-5)} y="8" width={xs(5) - xs(-5)} height={mid - 8} fill="var(--sunk)" /><line x1={L} x2={W - L} y1={mid} y2={mid} stroke="var(--ink)" />
            {#each TICKS as t (t)}<line x1={xs(t)} x2={xs(t)} y1={mid} y2={mid + 5} stroke="var(--ink)" /><text x={xs(t)} y={mid + 20} text-anchor={t === -15 ? 'start' : t === 15 ? 'end' : 'middle'} font-size="12" fill="var(--ink-3)">{t === 0 ? 'level' : Math.abs(t) + '%' + (Math.abs(t) === 15 ? ' or more ' : ' ') + (t < 0 ? 'behind' : 'ahead')}</text>{/each}
            {#each dots as x (x.id)}<circle cx={x.cx} cy={x.cy} r="4.5" fill={x.right ? 'var(--ink)' : 'none'} stroke={x.right ? 'var(--ink)' : 'var(--red-solid)'} stroke-width="1.5"><title>{x.coin}: ended {vs(x.e7, 'the coin it is compared with')}. {x.right ? 'Right' : 'Wrong'}.</title></circle>{/each}
          </svg>
        </div>
        <p class="plotkey"><span><i class="r"></i>Right</span><span><i class="w"></i>Wrong</span><span>The shaded band is "within 5%, up or down". A wrong call is as easy to find here as a right one.</span></p>
      </section>
    {/if}
    <section class="sec">
      <header><h2 class="h2">Every note on these coins</h2><span class="by">Newest first · showing {Math.min(shown, list.length)} of {list.length}</span></header>
      <p class="seg" role="group" aria-label="Which notes">{#each F as [k, label, fn] (k)}<button class="chip" aria-pressed={k === cur[0]} onclick={() => ((f = k), (shown = 20))}>{label} {r.notes.filter(fn).length}</button>{/each}</p>
      {#if list.length}
        <table class="tbl led stack">
          <thead><tr><th>Coin</th><th>Written</th><th>Call</th><th>Conditions</th><th>After 7 days</th></tr></thead>
          <tbody>
            {#each list.slice(0, shown) as x (x.id)}
              {@const cs = cells(x)}
              <tr class="pick" tabindex="0" aria-expanded={sel === x.id} onclick={() => (sel = sel === x.id ? null : x.id)} onkeydown={(e) => e.key === 'Enter' && (sel = sel === x.id ? null : x.id)}>
                <td class="c"><b>{x.coin.symbol || short(x.coin.mint)}</b><small>{x.coin.name}</small></td>
                <td>{dd(x.written_at)}, {hhmm(x.written_at)}</td>
                <td>{x.call?.said_words ?? ''}{#if x.call}<small>{x.call.confidence} of 100 sure</small>{/if}</td>
                <td><span class="cells">{#each cs as c, i (i)}<Cell st={c} />{/each}</span>{#if x.conditions.broken}<small>{x.conditions.broken} broken{x.conditions.last_broke_at ? ', ' + dd(x.conditions.last_broke_at) : ''}</small>{/if}</td>
                <td>{#if x.after_7_days}<Mark st={x.after_7_days.right ? 'holds' : 'broken'} word={x.after_7_days.right ? 'Right' : 'Wrong'} /><small>ended {vs(x.after_7_days.gap_points, bench(x))}</small>{:else}{#if weekOver(x)}<span class="muted">Week ended {dd(x.checked_on)}</span><small>marked when the closing prices are in</small>{:else}<span class="muted">Checked on {dd(x.checked_on)}</span>{#if x.since}<small>so far {vs(x.since.points, bench(x))}</small>{/if}{/if}{/if}</td>
              </tr>
              {#if sel === x.id}
                {@const g = x.after_7_days}
                <tr class="open"><td colspan="5">
                  <div class="det">
                    <div>
                      <h4>The note</h4>
                      <p>Written {ddy(x.written_at)}, {hhmm(x.written_at)} UTC. {x.conditions.total} {x.conditions.total === 1 ? 'condition' : 'conditions'}: {x.conditions.within} within limit{x.conditions.broken ? `, ${x.conditions.broken} broken` : ''}{x.conditions.close ? `, ${x.conditions.close} outside its limit` : ''}{x.conditions.unknown ? `, ${x.conditions.unknown} could not be checked` : ''}.</p>
                    </div>
                    <div>
                      {#if g}
                        <h4>The four prices behind the result</h4>
                        <table><tbody>
                          <tr><td></td><td class="faint">When written</td><td class="faint">7 days later</td></tr>
                          <tr><td>{x.coin.symbol}</td><td>{price(g.token.then_usd)}</td><td><button class="linkb" onclick={() => (stored = g.token.response_hash)}>{price(g.token.usd)}</button></td></tr>
                          <tr><td>{bench(x)}</td><td>{price(g.benchmark.then_usd)}</td><td><button class="linkb" onclick={() => (stored = g.benchmark.response_hash)}>{price(g.benchmark.usd)}</button></td></tr>
                        </tbody></table>
                        <p class="faint small">{g.source_words || 'Prices from CoinGecko.'} A price 7 days later opens what the source said.</p>
                      {:else}
                        <h4>After 7 days</h4><p>{weekOver(x) ? `The week ended on ${dd(x.checked_on)}. ${x.waiting || 'It is marked as soon as the closing prices are in.'}` : `Mandate checks this call on ${dd(x.checked_on)}.`}</p>
                      {/if}
                    </div>
                    <div><h4>Read it</h4><p><a class="btn sm" href="/coin/{encodeURIComponent(x.coin.mint)}">Open the note on {x.coin.symbol || 'this coin'}</a></p></div>
                  </div>
                </td></tr>
              {/if}
            {/each}
          </tbody>
        </table>
        <!-- Each call is graded against SOL with CoinGecko's prices. -->
        <Credit kind="price" />
        {#if list.length > shown}<p class="morep"><button class="btn sm" onclick={() => (shown += 20)}>{list.length - shown <= 20 ? (list.length - shown === 1 ? 'Show the other note' : `Show the other ${list.length - shown}`) : 'Show 20 more'}</button>{#if list.length - shown > 20} <span class="faint">{list.length - shown} more notes</span>{/if}</p>{/if}
      {:else}
        <p class="lede nomatch">No notes match "{cur[1]}" yet.</p>
      {/if}
    </section>
    {@render proof()}
    <section class="sec">
      <header><h2 class="h2">What the Record is</h2></header>
      <p class="lede what">Every call Mandate made on these coins, each checked against SOL 7 days after it was written and marked right or wrong. A wrong call stays as easy to find as a right one. No note is rewritten or removed, and each shows the date it was written and the prices behind its result.</p>
    </section>
    <Foot extra="Mandate checks each call 7 days after it was written" />
  {/if}
{/if}
{#snippet proof()}
  {#if overall}
    <section class="sec proof">
      <header><h2 class="h2">All of Mandate's calls</h2><span class="by">No coin is named here</span></header>
      <p class="lede">{overall}</p>
      <details class="verify"><summary>How calls are graded</summary><p>Each call is written, with its date, before its week starts. After 7 days it is graded against SOL with CoinGecko's prices, the same way for every call. Each note shows the four prices behind its result. The count is every graded call, right or wrong.</p></details>
    </section>
  {/if}
{/snippet}
{#if stored && r}<SourceSaid base={r.facts_base} hash={stored} onclose={() => (stored = null)} />{/if}

<style>
  .how { padding: 16px 0; font-size: 17px; }
  .alook { max-width: 640px; margin-top: 22px; }
  .asi { margin-top: 14px; }
  .verify { margin-top: 12px; max-width: 72ch; }
  .verify summary { cursor: pointer; font-weight: 600; }
  .verify p { margin-top: 8px; font-size: 14.5px; color: var(--ink-2); }
  .seg { margin: 14px 0 4px; }
  .plot svg { display: block; width: 100%; height: auto; margin-top: 14px; }
  .plotkey { display: flex; gap: 20px; flex-wrap: wrap; font-size: 13px; color: var(--ink-2); margin-top: 8px; }
  .plotkey i { display: inline-block; width: 10px; height: 10px; border-radius: 50%; margin-right: 6px; vertical-align: -1px; }
  .plotkey i.r { background: var(--ink); }
  .plotkey i.w { border: 1.5px solid var(--red-solid); }
  .led td.c b { font-weight: 700; display: block; }
  .led tr[aria-expanded='true'] td { border-bottom-color: transparent; background: var(--sunk); }
  .led .open td { background: var(--sunk); padding: 0 12px 20px 0; }
  .led .det { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 28px; padding: 4px 0 0; }
  .det h4 { font: 600 13px var(--sans); color: var(--ink-3); margin: 0 0 4px; }
  .det p { font-size: 14.5px; }
  .det .small { font-size: 13px; margin-top: 6px; }
  .det table { border-collapse: collapse; font-size: 14px; }
  .det td { padding: 3px 14px 3px 0; border: 0; background: none; }
  .linkb { border: 0; background: none; padding: 0; color: var(--green); text-decoration: underline; text-underline-offset: 3px; text-decoration-thickness: 1px; }
  .morep { margin-top: 16px; }
  .morep .faint { font-size: 13px; margin-left: 8px; }
  .nomatch { padding: 20px 0; font-size: 16px; }
  .what { font-size: 16px; padding: 16px 0 0; }
  @media (max-width: 860px) {
    .led .det { grid-template-columns: 1fr; gap: 14px; }
    .led .open { display: block; }
    .led .det table tr { display: table-row; padding: 0; border: 0; }
    .led .det table td { display: table-cell; padding: 3px 14px 3px 0; }
  }
</style>
