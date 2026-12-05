<!--
  PositionCard: one open position as a cutting you can pick up (effects studio, hard offset shadow; the Newsprint
  card). At rest: the ticker and its class, the value, the gain on paper as a signed figure with its arrow glyph and
  word colour (colour is never the only signal), how much is held at what average, and the exit plan as a small
  track: the average cost on the left, each exit price as a tick, the price now as the dot. A currency shows its rate
  instead. A broken thesis carries a stamp. Under the plan, the trade thesis the position locked (operator, 15 Oct
  2026: one locked thesis per trade): "Trade thesis, locked [date]", how its conditions stand, one mark per condition
  (its state in shape and word, never colour alone), or "No thesis locked". A broken one stamps the card "Thesis
  broken: close" and the page puts Close position under it. It rises into place the first time it scrolls into view,
  leans toward the pointer and lifts off its shadow on hover; a click opens the position's file (log, thesis, exit plan).
  Under the card, outside its button (a button never holds another), the footer the page passes: the position's
  research and thesis actions (PositionActions).
  Props: h (the holding), i (stagger index), selected, onopen, footer (a snippet under the card).
  Each mark's tip says what the condition compared (operator, 18 Oct 2026: "I don't know by what figures it does"):
  the claim, its state and the core's reading line ("Revenue floor: total value locked read $347.5M on 16 Oct, below
  the $400.0M floor (2 checks in a row). At lock it read $349.7M."). A broken or faulty condition also shows its
  figures in a line under the marks; a faulty one is drawn hollow with a slash and is never counted.
  Hooks: [data-position={ticker}], [data-card-trade][data-lock-state], [data-card-cond][data-state], [data-card-fig={id}].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { PortfolioHolding } from '#lib/api';
  import Glyph from '#lib/components/Glyph.svelte';
  import { tilt } from '#lib/motion/pointer';
  import { reveal } from '#lib/motion/reveal';
  import { flashOnChange } from '#lib/motion/flash';
  import ChainTag from '#lib/components/ChainTag.svelte';
  import PriceNote from '#lib/components/PriceNote.svelte';
  import { dollars, pct, price, qty, rate, KIND, up } from './words';
  import { lockSummary, type LockPredicate } from './trade';

  let { h, i = 0, selected = false, onopen, footer }: { h: PortfolioHolding; i?: number; selected?: boolean; onopen: (h: PortfolioHolding) => void; footer?: Snippet } = $props();

  const isUp = $derived(up(h.pnl));
  const lock = $derived(h.trade_thesis ?? null);
  const lockable = $derived(h.asset_type !== 'fx' && h.asset_type !== 'cash');
  const MARK: Record<string, string> = { holding: 'holds', tripping: 'tripping', broken: 'broken', unevaluable: 'cannot be checked', faulty: 'faulty condition, not counted' };
  const markTip = (c: LockPredicate) => `${c.claim.replace(/\.$/, '')}: ${MARK[c.state] ?? c.state}.${c.faulty_reason ? ` ${c.faulty_reason.replace(/\.$/, '')}.` : ''}${c.reading?.words.line ? ` ${c.reading.words.line}` : ''}`;
  // the conditions whose figures the card says out loud: what broke the trade, and what is not counted
  const loud = $derived((lock?.conditions ?? []).filter((c) => c.reading && ((c.state === 'broken' && c.severity === 'fatal') || c.state === 'faulty')));
  const ladder = $derived((h.exit_ladder ?? []).filter((r) => Number(r.price) > 0).sort((a, b) => a.price - b.price));
  // The exit track runs from the average cost to the highest exit (or the price now, if it is past every exit).
  const track = $derived.by(() => {
    if (!ladder.length || !h.avg_price) return null;
    const lo = Math.min(h.avg_price, h.current_price ?? h.avg_price), hi = Math.max(ladder[ladder.length - 1].price, h.current_price ?? 0);
    const at = (v: number) => (hi > lo ? ((v - lo) / (hi - lo)) * 100 : 0);
    const hit = ladder.filter((r) => (h.current_price ?? 0) >= r.price).length;
    return { ticks: ladder.map((r) => ({ left: at(r.price), label: r.label, hit: (h.current_price ?? 0) >= r.price })), now: at(h.current_price ?? lo), hit };
  });
</script>

<div class="cell" {@attach reveal(i)}>
  <button type="button" class="card fx-card" data-position={h.ticker} data-selected={selected ? 'true' : undefined} aria-pressed={selected}
    aria-label={`${h.ticker}, worth ${dollars(h.value)}, ${dollars(h.pnl, true)} on paper. Open its log, thesis and exit plan.`} onclick={() => onopen(h)}>
    <span class="face" use:tilt={{ max: 3 }}>
      <span class="top">
        <span class="tk">{h.ticker}</span>
        <span class="chip t-label">{KIND[h.asset_type] ?? h.asset_type}</span>
        {#if h.place}<span class="t-label"><ChainTag place={h.place} /></span>{/if}
        {#if lock?.state === 'broken'}<span class="chip stamp t-label" data-trade-stamp><Glyph name="octagon-alert" />Thesis broken: close</span>
        {:else if h.invalidated}<span class="chip stamp t-label"><Glyph name="shield-x" />Thesis broken</span>{/if}
        <span class="open" aria-hidden="true"><Glyph name="maximize-2" /></span>
      </span>
      <span class="val t-tile" use:flashOnChange={Math.round(h.value ?? 0)}>{dollars(h.value)}</span>
      <span class="chg t-data" class:upc={isUp} class:down={!isUp}>
        <Glyph name={isUp ? 'arrow-up-right' : 'arrow-down-right'} label={isUp ? 'up' : 'down'} />{dollars(h.pnl, true)} ({pct(h.pnl_percent)}) on paper
      </span>
      <span class="held t-secondary">
        {#if h.asset_type === 'fx'}{qty(h.qty)} {h.ticker} · {rate(h)}
        {:else}{qty(h.qty)} at {price(h.avg_price)} average · now {price(h.current_price)}{/if}
      </span>
      {#if h.price_why}<span class="t-caption"><PriceNote why={h.price_why} price={h.current_price} asOf={h.price_as_of} /></span>{/if}
      {#if h.note}<span class="note t-secondary">“{h.note}”</span>{/if}
      <span class="plan">
        {#if track}
          <span class="t-label plan-k">Exit plan · {track.hit} of {ladder.length} reached</span>
          <span class="track" aria-hidden="true">
            <i class="rule"></i>
            {#each track.ticks as t (t.label + t.left)}<i class="tick" class:hit={t.hit} style:left={`${t.left}%`}></i>{/each}
            <i class="now" style:left={`${Math.max(0, Math.min(100, track.now))}%`}></i>
          </span>
        {:else if h.moon_target > 0 && h.asset_type !== 'fx'}
          <span class="t-label plan-k">Target {price(h.moon_target)} · {Math.round(h.moon_progress)}% of the way</span>
          <span class="meter" aria-hidden="true"><i style:transform="scaleX({Math.min(1, Math.max(0, h.moon_progress / 100))})"></i></span>
        {:else}
          <span class="t-label plan-k muted">No exit plan yet</span>
        {/if}
      </span>
      {#if lockable}
        <span class="trade" data-card-trade data-lock-state={lock?.state ?? 'none'}>
          {#if lock}
            <span class="t-label trade-k"><Glyph name="lock" />{lock.label}</span>
            <span class="t-caption trade-s">{lockSummary(lock)}</span>
            <span class="marks">
              {#each lock.conditions as c (c.predicate_id)}<i class="mark" data-card-cond={c.predicate_id} data-state={c.state} data-sev={c.severity} title={markTip(c)}></i>{/each}
            </span>
            {#each loud as c (c.predicate_id)}
              <span class="t-caption trade-fig" data-card-fig={c.predicate_id} data-state={c.state}>{c.state === 'faulty' ? 'Faulty, not counted: ' : ''}{c.name ?? c.predicate_id} {c.reading?.words.latest ? `read ${c.reading.words.latest}` : 'has no reading'}, {c.reading?.words.rule}{c.reading?.words.gap ? ` (${c.reading.words.gap})` : ''}</span>
            {/each}
          {:else}
            <span class="t-label trade-k muted"><Glyph name="lock-open" />No thesis locked</span>
          {/if}
        </span>
      {/if}
    </span>
  </button>
  {#if footer}<div class="foot">{@render footer()}</div>{/if}
</div>

<style>
  .cell { min-width: 0; display: grid; align-content: start; }
  .foot { min-width: 0; margin-top: var(--size-2); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-app); }
  .card { display: grid; width: 100%; padding: 0; border: 0; border-radius: var(--radius-md); color: var(--fg); font: inherit; text-align: left; cursor: pointer; }
  .card:focus-visible { outline: 2px solid var(--fg); outline-offset: 3px; }
  .card[data-selected="true"]::after { box-shadow: inset 0 0 0 2px var(--fg); }
  .face { display: grid; gap: var(--size-1); padding: var(--size-4) var(--size-4) var(--size-4); min-width: 0; }
  .top { display: flex; align-items: center; gap: var(--size-2); min-width: 0; }
  .tk { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .chip { display: inline-flex; align-items: center; gap: 4px; padding: 1px 6px; color: var(--fg-muted); border: 1px solid var(--border-subtle); clip-path: polygon(4px 0, 100% 0, 100% calc(100% - 4px), calc(100% - 4px) 100%, 0 100%, 0 4px); white-space: nowrap; }
  .stamp { color: var(--fg-danger); border-color: currentColor; }
  .open { margin-left: auto; display: inline-flex; color: var(--fg-muted); opacity: 0.5; }
  @media (hover: hover) { .card:hover .open { opacity: 1; color: var(--fg); } }
  .val { margin-top: var(--size-2); }
  .chg { display: inline-flex; align-items: baseline; gap: 2px; }
  .chg :global(.glyph) { align-self: center; }
  .upc { color: var(--fg-success); } .down { color: var(--fg-danger); }
  .held, .note { color: var(--fg-muted); }
  .note { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .plan { display: grid; gap: 6px; margin-top: var(--size-3); padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .plan-k { color: var(--fg-muted); }
  .muted { color: var(--fg-muted); }
  .track { position: relative; height: 12px; }
  .rule { position: absolute; left: 0; right: 0; top: 50%; height: 2px; margin-top: -1px; background: var(--border-subtle); }
  .tick { position: absolute; top: 1px; bottom: 1px; width: 2px; margin-left: -1px; background: var(--fg-muted); }
  .tick.hit { background: var(--fg-success); }
  .now { position: absolute; top: 50%; width: 10px; height: 10px; margin: -5px 0 0 -5px; border-radius: var(--radius-pill); background: var(--fg); box-shadow: 0 0 0 2px var(--bg-app); }
  .trade { display: grid; gap: 4px; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .trade-k { display: inline-flex; align-items: center; gap: 6px; color: var(--fg); }
  .trade-k.muted { color: var(--fg-muted); }
  .trade-s { color: var(--fg-muted); }
  .trade[data-lock-state="broken"] .trade-s { color: var(--fg-danger-strong); font-weight: 500; }
  .trade[data-lock-state="tripping"] .trade-s, .trade[data-lock-state="failing"] .trade-s { color: var(--fg-warning-strong); }
  .marks { display: flex; flex-wrap: wrap; gap: 4px; }
  /* A condition's state in shape: a ring holds, a half fill trips, a solid square broke; a dashed ring cannot be read. */
  .mark { width: 10px; height: 10px; border: 1.5px solid var(--fg-muted); border-radius: var(--radius-pill); }
  .mark[data-state="tripping"] { border-color: var(--fg-warning); background: linear-gradient(to top, var(--fg-warning) 50%, transparent 50%); }
  .mark[data-state="broken"] { border-color: var(--fg-danger); background: var(--fg-danger); border-radius: 1px; }
  .mark[data-state="unevaluable"] { border-style: dashed; }
  .mark[data-state="faulty"] { border-color: var(--fg-warning); border-style: dotted; background: linear-gradient(135deg, transparent 44%, var(--fg-warning) 44% 56%, transparent 56%); }
  .trade-fig { color: var(--fg-muted); text-wrap: pretty; }
  .trade-fig[data-state="broken"] { color: var(--fg-danger-strong); }
  .trade-fig[data-state="faulty"] { color: var(--fg-warning-strong); }
  .meter { position: relative; height: 4px; background: var(--border-subtle); overflow: hidden; }
  .meter i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  @media (prefers-reduced-motion: no-preference) {
    .cell:global([data-reveal="wait"]) { opacity: 0; }
    .cell:global([data-reveal="in"]) { animation: pf-rise 560ms calc(var(--i, 0) * 70ms) var(--ease-studio) both; }
  }
  @keyframes -global-pf-rise { from { opacity: 0; transform: perspective(900px) translateY(24px) rotateX(8deg); } }
</style>
