<!--
  PositionCard: one open position as a cutting you can pick up (effects studio, hard offset shadow; the Newsprint
  card; shared by platform/ui, decision D23, from the research console's portfolio card). At rest: the symbol and its
  kind chip, the value, the change as a signed figure with its arrow glyph and word colour (colour is never the only
  signal), a held line, an optional drawing (viz snippet: a price spark, a gap bar), and the exit plan as a small
  track: the entry on the left, each exit as a tick (filled when reached), the price now as the dot; or a meter toward
  one target. Under the plan, the conditions the position stands on as marks, one per condition, their state in shape
  and word (a ring holds, a half fill trips, a solid square broke, dashed cannot be read, dotted is faulty), each with
  its tip, and the loud lines (what broke). A stamp names a broken thesis. It rises into place the first time it
  scrolls into view, leans toward the pointer and lifts off its shadow on hover; a click calls onopen. Under the card,
  outside its button, the footer the page passes.
  Props: symbol, kind, place (a small tag after the kind), stamp, value, flashKey (the number whose change flashes the
  value), change ({ text, dir }), held, note, viz (snippet), plan ({ label?, entry, now, exits: { price, label }[] }),
  meter ({ label, progress 0 to 1 }), marks ({ label, summary?, state?, items: { id, state, tip }[], loud?: { id, state, text }[] }),
  i (stagger index), selected, label (the button's accessible name), onopen, footer (snippet).
  Hooks: [data-position={symbol}], [data-card-trade][data-lock-state], [data-card-cond][data-state], [data-card-fig={id}].
-->
<script lang="ts" module>
  export type MarkState = 'holding' | 'tripping' | 'broken' | 'unevaluable' | 'faulty';
  export type CardMarks = { label: string; summary?: string; state?: string; locked?: boolean; items: { id: string; state: MarkState; tip: string }[]; loud?: { id: string; state: MarkState; text: string }[] };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import Glyph from './Glyph.svelte';
  import { tilt } from '../motion/pointer';
  import { reveal } from '../motion/reveal';
  import { flashOnChange } from '../motion/flash';

  let { symbol, kind, place, stamp, value, flashKey, change, held, note, viz, plan, meter, marks, i = 0, selected = false, label, onopen, footer }: {
    symbol: string; kind?: string; place?: string; stamp?: string; value: string; flashKey?: number | string | null;
    change?: { text: string; dir: 'up' | 'down' | 'flat' }; held?: string; note?: string; viz?: Snippet;
    plan?: { label?: string; entry: number; now: number | null; exits: { price: number; label: string }[] } | null;
    meter?: { label: string; progress: number } | null; marks?: CardMarks | null; i?: number; selected?: boolean; label?: string;
    onopen?: () => void; footer?: Snippet;
  } = $props();

  const ladder = $derived((plan?.exits ?? []).filter((r) => r.price > 0).sort((a, b) => a.price - b.price));
  const track = $derived.by(() => {
    if (!plan || !ladder.length || !plan.entry) return null;
    const now = plan.now ?? plan.entry;
    const lo = Math.min(plan.entry, now), hi = Math.max(ladder[ladder.length - 1].price, now);
    const at = (v: number) => (hi > lo ? ((v - lo) / (hi - lo)) * 100 : 0);
    const hit = ladder.filter((r) => now >= r.price).length;
    return { ticks: ladder.map((r) => ({ left: at(r.price), label: r.label, hit: now >= r.price })), now: at(now), hit };
  });
</script>

<div class="cell" {@attach reveal(i)}>
  <button type="button" class="card fx-card" data-position={symbol} data-selected={selected ? 'true' : undefined} aria-pressed={selected}
    aria-label={label ?? `${symbol}, ${value}${change ? `, ${change.text}` : ''}.`} onclick={() => onopen?.()}>
    <span class="face" use:tilt={{ max: 3 }}>
      <span class="top">
        <span class="tk">{symbol}</span>
        {#if kind}<span class="chip t-label">{kind}</span>{/if}
        {#if place}<span class="t-label muted">{place}</span>{/if}
        {#if stamp}<span class="chip stamp t-label" data-trade-stamp><Glyph name="octagon-alert" />{stamp}</span>{/if}
        <span class="open" aria-hidden="true"><Glyph name="maximize-2" /></span>
      </span>
      <span class="val t-tile" use:flashOnChange={flashKey ?? value}>{value}</span>
      {#if change}
        <span class="chg t-data" class:upc={change.dir === 'up'} class:down={change.dir === 'down'}>
          {#if change.dir !== 'flat'}<Glyph name={change.dir === 'up' ? 'arrow-up-right' : 'arrow-down-right'} label={change.dir} />{/if}{change.text}
        </span>
      {/if}
      {#if held}<span class="held t-secondary">{held}</span>{/if}
      {#if note}<span class="note t-secondary">{note}</span>{/if}
      {#if viz}<span class="viz">{@render viz()}</span>{/if}
      {#if track || meter || plan === null}
        <span class="plan">
          {#if track}
            <span class="t-label plan-k">{plan?.label ?? 'Exit plan'} · {track.hit} of {ladder.length} reached</span>
            <span class="track" aria-hidden="true">
              <i class="rule"></i>
              {#each track.ticks as t (t.label + t.left)}<i class="tick" class:hit={t.hit} style:left={`${t.left}%`}></i>{/each}
              <i class="now" style:left={`${Math.max(0, Math.min(100, track.now))}%`}></i>
            </span>
          {:else if meter}
            <span class="t-label plan-k">{meter.label}</span>
            <span class="meter" aria-hidden="true"><i style:transform="scaleX({Math.min(1, Math.max(0, meter.progress))})"></i></span>
          {:else}
            <span class="t-label plan-k muted">No exit plan yet</span>
          {/if}
        </span>
      {/if}
      {#if marks}
        <span class="trade" data-card-trade data-lock-state={marks.state ?? 'none'}>
          <span class="t-label trade-k" class:muted={!marks.items.length}><Glyph name={marks.locked === false ? 'lock-open' : 'lock'} />{marks.label}</span>
          {#if marks.summary}<span class="t-caption trade-s">{marks.summary}</span>{/if}
          {#if marks.items.length}
            <span class="marks">
              {#each marks.items as c (c.id)}<i class="mark" data-card-cond={c.id} data-state={c.state} title={c.tip}></i>{/each}
            </span>
          {/if}
          {#each marks.loud ?? [] as c (c.id)}<span class="t-caption trade-fig" data-card-fig={c.id} data-state={c.state}>{c.text}</span>{/each}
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
  .card:focus-visible { outline: 2px solid var(--ring); outline-offset: 3px; }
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
  .mark[data-state="broken"] { border-color: var(--fg-danger); background: var(--fg-danger); border-radius: var(--radius-hair); }
  .mark[data-state="unevaluable"] { border-style: dashed; }
  .mark[data-state="faulty"] { border-color: var(--fg-warning); border-style: dotted; background: linear-gradient(135deg, transparent 44%, var(--fg-warning) 44% 56%, transparent 56%); }
  .trade-fig { color: var(--fg-muted); text-wrap: pretty; }
  .trade-fig[data-state="broken"] { color: var(--fg-danger-strong); }
  .trade-fig[data-state="faulty"] { color: var(--fg-warning-strong); }
  .viz { display: block; margin-top: var(--size-2); min-width: 0; }
  .meter { position: relative; height: 4px; background: var(--border-subtle); overflow: hidden; }
  .meter i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  @media (prefers-reduced-motion: no-preference) {
    .cell:global([data-reveal="wait"]) { opacity: 0; }
    .cell:global([data-reveal="in"]) { animation: card-cut-rise 560ms calc(var(--i, 0) * 70ms) var(--ease-studio) both; }
  }
  @keyframes -global-card-cut-rise { from { opacity: 0; transform: perspective(900px) translateY(24px) rotateX(8deg); } }
</style>
