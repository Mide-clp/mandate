<!--
  GainStory: realised against unrealised, told plainly. A split bar of what the book is made of: what was put in, the
  gain on paper (still open, moves with every price) and the gain banked (locked in when something was sold), each
  labelled under its segment with its figure, then one sentence in the book's own numbers. Under it three cards
  (PopCard: rise on reveal, tilt, hard shadow, morph open): On paper (each open position's gain), Banked (each sale
  that locked a gain or a loss, closed positions and part sales), and How it is built (spread, swings, the biggest
  position, which positions move together). The bar grows from the left the first time; reduced motion draws it.
  Props: a (the book's analytics), holdings (open positions).
  Hooks: [data-split], [data-seg="in|paper|banked"].
-->
<script lang="ts">
  import type { BookAnalytics, PortfolioHolding } from '#lib/api';
  import PopCard from '#lib/components/PopCard.svelte';
  import BookBar from '#lib/components/BookBar.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import { dollars, pct, day, KIND } from './words';

  let { a, holdings }: { a: BookAnalytics; holdings: PortfolioHolding[] } = $props();
  const t = $derived(a.totals);
  const paper = $derived(t.unrealized_pnl);
  const banked = $derived(t.realized_pnl);
  // Segment widths: losses take no width (the label still says them); the bar shows what is there.
  const parts = $derived.by(() => {
    const segs = [{ id: 'in', v: Math.max(0, t.invested) }, { id: 'paper', v: Math.max(0, paper) }, { id: 'banked', v: Math.max(0, banked) }];
    const sum = segs.reduce((s, x) => s + x.v, 0) || 1;
    return segs.map((x) => ({ ...x, share: x.v / sum }));
  });
  const ahead = $derived(paper + banked);
  const sentence = $derived(
    `${ahead >= 0 ? 'The book is ahead by' : 'The book is behind by'} ${dollars(Math.abs(ahead))}: ${dollars(paper, true)} is on paper and still moves with prices; ${dollars(banked, true)} was banked when you sold.`,
  );
  const sales = $derived.by(() => {
    const closed = (a.closed_positions ?? []).map((c) => ({ key: `c-${c.subject_id}`, ticker: c.ticker, v: c.realized, when: c.last_change, what: 'Sold out' }));
    const part = holdings.filter((h) => Math.abs(h.realized_pnl) > 0.005).map((h) => ({ key: `p-${h.subject_id}`, ticker: h.ticker, v: h.realized_pnl, when: h.last_change, what: 'Sold some, still held' }));
    return [...closed, ...part].sort((x, y) => Math.abs(y.v) - Math.abs(x.v));
  });
  const byPaper = $derived([...holdings].sort((x, y) => (y.pnl ?? 0) - (x.pnl ?? 0)));
  const r = $derived(a.risk);
  const classes = $derived(Object.entries(a.by_class ?? {}).filter(([, c]) => c.count > 0).sort((x, y) => y[1].value - x[1].value));
  const corr = $derived.by(() => {
    const pairs = (a.correlation ?? []).filter((p) => p.ticker1 !== p.ticker2);
    const names: string[] = [];
    for (const p of pairs) for (const n of [p.ticker1, p.ticker2]) if (!names.includes(n)) names.push(n);
    const m = new Map(pairs.flatMap((p) => [[`${p.ticker1}|${p.ticker2}`, p.correlation], [`${p.ticker2}|${p.ticker1}`, p.correlation]] as const));
    return { names: names.slice(0, 6), at: (x: string, y: string) => (x === y ? 1 : m.get(`${x}|${y}`) ?? null) };
  });
  const together = $derived.by(() => {
    const p = [...(a.correlation ?? [])].filter((x) => x.ticker1 !== x.ticker2).sort((x, y) => y.correlation - x.correlation)[0];
    return p ? `${p.ticker1} and ${p.ticker2} move together most (${p.correlation.toFixed(2)}).` : 'Not enough shared price history to say which positions move together.';
  });
</script>

<div class="story" data-component="GainStory">
  <figure class="split" data-split>
    <div class="bar" aria-hidden="true">
      {#each parts as p (p.id)}<i class="seg" data-seg={p.id} style:flex-grow={p.share}></i>{/each}
    </div>
    <figcaption class="labels">
      <span class="lab" data-seg="in"><span class="t-label">Put in</span><span class="t-data">{dollars(t.invested)}</span></span>
      <span class="lab" data-seg="paper"><span class="t-label"><i class="sw paper"></i>On paper</span><span class="t-data" class:upc={paper >= 0} class:down={paper < 0}>{dollars(paper, true)}</span></span>
      <span class="lab" data-seg="banked"><span class="t-label"><i class="sw banked"></i>Banked</span><span class="t-data" class:upc={banked >= 0} class:down={banked < 0}>{dollars(banked, true)}</span></span>
    </figcaption>
  </figure>
  <p class="t-body sentence">{sentence}</p>

  <div class="cards">
    <PopCard id="pf-paper" kicker="On paper" title="The gain still open" line="Moves with every price until you sell. Highest first." i={0}>
      {#snippet figure()}<span class:upc={paper >= 0} class:down={paper < 0}>{dollars(paper, true)}</span>{/snippet}
      {#snippet viz()}<span class="mini">{#each byPaper.slice(0, 8) as h (h.subject_id)}<i class:neg={(h.pnl ?? 0) < 0} style:transform="scaleY({Math.min(1, Math.abs(h.pnl ?? 0) / Math.max(1, ...byPaper.map((x) => Math.abs(x.pnl ?? 0))))})"></i>{/each}</span>{/snippet}
      {#snippet detail()}
        <p class="t-secondary muted lead">{pct(t.pnl_percent)} on {dollars(t.invested)} put in. Nothing here is locked in until you sell.</p>
        <ul class="rows">
          {#each byPaper as h (h.subject_id)}
            <li><span class="nm">{h.ticker}<span class="t-caption muted"> {KIND[h.asset_type] ?? ''}</span></span><span class="t-data muted">{dollars(h.value)}</span><span class="t-data" class:upc={(h.pnl ?? 0) >= 0} class:down={(h.pnl ?? 0) < 0}>{dollars(h.pnl, true)} ({pct(h.pnl_percent)})</span></li>
          {/each}
        </ul>
      {/snippet}
    </PopCard>

    <PopCard id="pf-banked" kicker="Banked" title="Gains locked in by selling" line={sales.length ? `From ${sales.length} sale${sales.length === 1 ? '' : 's'}; prices no longer move it.` : 'Nothing sold yet, so nothing is locked in.'} i={1}>
      {#snippet figure()}<span class:upc={banked >= 0} class:down={banked < 0}>{dollars(banked, true)}</span>{/snippet}
      {#snippet viz()}<span class="stamp t-label"><Glyph name="check" />Locked in</span>{/snippet}
      {#snippet detail()}
        <p class="t-secondary muted lead">Each sale banks the difference between what you sold for and what that part cost.</p>
        {#if sales.length}
          <ul class="rows">
            {#each sales as s (s.key)}
              <li><span class="nm">{s.ticker}<span class="t-caption muted"> {s.what}</span></span><span class="t-data muted">{day(s.when)}</span><span class="t-data" class:upc={s.v >= 0} class:down={s.v < 0}>{dollars(s.v, true)}</span></li>
            {/each}
          </ul>
        {:else}<p class="t-secondary muted">No sales in this book yet.</p>{/if}
      {/snippet}
    </PopCard>

    <PopCard id="pf-built" kicker="How it is built" title="Spread, swings and size" line={`Biggest position is ${Math.round(r.concentration)}% of the book; spread score ${r.diversification_score} of 100.`} i={2}>
      {#snippet figure()}<span>{r.diversification_score}<span class="of">/100</span></span>{/snippet}
      {#snippet viz()}<span class="meter"><i style:transform="scaleX({Math.min(1, Math.max(0, r.diversification_score / 100))})"></i></span>{/snippet}
      {#snippet detail()}
        <BookBar positions={holdings} />
        <dl class="risk">
          <div><dt class="t-label">Spread score</dt><dd class="t-data">{r.diversification_score} of 100</dd><dd class="t-caption muted">Higher means the money is spread over more positions.</dd></div>
          <div><dt class="t-label">Biggest position</dt><dd class="t-data">{Math.round(r.concentration)}%</dd><dd class="t-caption muted">Share of the book in the largest single holding.</dd></div>
          <div><dt class="t-label">Swings</dt><dd class="t-data">about {Math.round(r.volatility)}% a year</dd><dd class="t-caption muted">How far the book's value tends to move in a year.</dd></div>
          <div><dt class="t-label">Return for the risk</dt><dd class="t-data">{r.sharpe.toFixed(2)}</dd><dd class="t-caption muted">Gain per unit of swing (the Sharpe ratio); above 1 is strong.</dd></div>
          <div><dt class="t-label">Buying near lows</dt><dd class="t-data">{Math.round(r.avg_efficiency)}%</dd><dd class="t-caption muted">How close your buys sat to the lowest price, on average.</dd></div>
        </dl>
        {#if classes.length}
          <p class="t-label muted sub">By kind of asset</p>
          <ul class="rows">
            {#each classes as [k, c] (k)}<li><span class="nm">{KIND[k] ?? k}<span class="t-caption muted"> {c.count} held</span></span><span class="t-data muted">{t.value ? Math.round((c.value / t.value) * 100) : 0}%</span><span class="t-data">{dollars(c.value)}</span></li>{/each}
          </ul>
        {/if}
        <p class="t-label muted sub">Which positions move together</p>
        <p class="t-secondary">{together}</p>
        {#if corr.names.length > 1}
          <div class="corr-wrap"><table class="corr">
            <caption class="sr-only">How closely each pair of positions moves together, from minus 1 (opposite) to 1 (in step)</caption>
            <thead><tr><td></td>{#each corr.names as n (n)}<th scope="col" class="t-caption">{n}</th>{/each}</tr></thead>
            <tbody>
              {#each corr.names as y (y)}
                <tr><th scope="row" class="t-caption">{y}</th>
                  {#each corr.names as x (x)}{@const v = corr.at(x, y)}<td class="t-data c" data-v={v === null ? 'none' : v >= 0.5 ? 'hi' : v <= -0.2 ? 'neg' : 'lo'}>{v === null ? 'not known' : v.toFixed(2)}</td>{/each}
                </tr>
              {/each}
            </tbody>
          </table></div>
        {/if}
      {/snippet}
    </PopCard>
  </div>
</div>

<style>
  .story { display: grid; gap: var(--size-4); padding-top: var(--size-3); }
  p { margin: 0; }
  .muted { color: var(--fg-muted); }
  .upc { color: var(--fg-success); } .down { color: var(--fg-danger); }
  .split { margin: 0; display: grid; gap: var(--size-2); }
  .bar { display: flex; gap: 3px; height: 28px; transform-origin: left; }
  .seg { flex-basis: 0; min-width: 4px; }
  .seg[data-seg="in"] { background: var(--fg); }
  .seg[data-seg="paper"] { background: repeating-linear-gradient(45deg, var(--fg-success) 0 2px, transparent 2px 6px); box-shadow: inset 0 0 0 1px var(--fg-success); }
  .seg[data-seg="banked"] { background: var(--fg-success); }
  .labels { display: flex; flex-wrap: wrap; gap: var(--size-2) var(--size-8); }
  .lab { display: grid; gap: 2px; }
  .lab .t-label { display: inline-flex; align-items: center; gap: 6px; color: var(--fg-muted); }
  .sw { width: 10px; height: 10px; display: inline-block; }
  .sw.paper { background: repeating-linear-gradient(45deg, var(--fg-success) 0 2px, transparent 2px 4px); box-shadow: inset 0 0 0 1px var(--fg-success); }
  .sw.banked { background: var(--fg-success); }
  .sentence { max-width: 72ch; }
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr)); gap: var(--size-6); margin-top: var(--size-2); }
  .of { font-size: var(--text-h2); color: var(--fg-muted); }
  .mini { display: flex; align-items: flex-end; gap: 4px; height: 40px; }
  .mini i { flex: 1; height: 100%; background: var(--fg); transform-origin: bottom; }
  .mini i.neg { background: var(--fg-danger); }
  .stamp { display: inline-flex; align-items: center; gap: 6px; padding: 4px 10px; border: 1px solid var(--fg-success); color: var(--fg-success); clip-path: polygon(5px 0, 100% 0, 100% calc(100% - 5px), calc(100% - 5px) 100%, 0 100%, 0 5px); }
  .meter { display: block; position: relative; height: 6px; background: var(--border-subtle); overflow: hidden; }
  .meter i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  .lead { margin-bottom: var(--size-3); }
  .rows { margin: 0 0 var(--size-3); padding: 0; list-style: none; }
  .rows li { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; column-gap: var(--size-4); align-items: baseline; padding: 8px 0; border-bottom: 1px solid var(--border-subtle); }
  .nm .t-caption { margin-left: 6px; font-weight: 400; }
  .nm { font-weight: 500; min-width: 0; overflow-wrap: anywhere; }
  .risk { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-3) var(--size-5); margin: var(--size-3) 0; }
  .risk div { display: grid; gap: 2px; }
  .risk dt { color: var(--fg-muted); }
  .risk dd { margin: 0; }
  .sub { margin-top: var(--size-3); margin-bottom: var(--size-1); }
  .corr-wrap { overflow-x: auto; }
  .corr { border-collapse: collapse; margin-top: var(--size-2); }
  .corr th { padding: 4px 8px; color: var(--fg-muted); font-weight: 500; text-align: center; }
  .c { width: 56px; height: 32px; text-align: center; border: 1px solid var(--bg-app); }
  .c[data-v="hi"] { background: var(--fg); color: var(--bg-app); }
  .c[data-v="lo"] { background: var(--bg-subtle); }
  .c[data-v="neg"] { background: var(--bg-subtle); color: var(--fg-danger); }
  .c[data-v="none"] { color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) { .bar { animation: pf-grow 500ms var(--ease-enter) both; } }
  @keyframes -global-pf-grow { from { scale: 0 1; } }
  @media (width < 1024px) { .cards { grid-template-columns: minmax(0, 1fr); gap: var(--size-5); } .risk { grid-template-columns: minmax(0, 1fr); } }
</style>
