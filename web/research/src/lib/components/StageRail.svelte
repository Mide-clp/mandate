<!--
  StageRail: the research pipeline at a glance, one station per stage in the order a find moves (Find new, Safety
  check, Scouting, Sign-off, Deep research, Verdict), and the side stages (Portfolio jobs, then Themes) beside the flow
  after one dashed rule. Each
  station is a link to its page: its number, its name, one figure (Find new: found today; the rest: what waits there)
  with its caption, and its state in words (Running, 2 running, Paused, Held, Asks you, Off; Themes reads Off while its
  switch is off, which is its default), so state is never colour
  alone. A paused station is hatched in the warning hue with a pause glyph.
  Under the stations runs a conveyor line, one node under each station and one wire from station to station. The wires
  carry the motion, and it means something: while a stage has work waiting or running, ink dots travel along the wire
  into it, centre to centre; when the stage is paused with work waiting, the dots stop and pile up against a bar at its
  node. Nothing waiting, the wire stands still. A running stage's state carries a live dot.
  On a stage page (variant strip) the current station has the 2 px ink rule, which travels from the station you came
  from; the stations deal in once per session. On the landing (variant hero) each station adds its one plain line.
  Phone: the strip scrolls sideways inside itself and keeps the current station in view; the hero stacks the
  stations in one column with the conveyor running down their left edge. Reduced motion: the dots sit still, nothing deals or travels.
  Props: stages (RailStage[] from GET /api/stages; null while loading), current (a stage key), variant (strip|hero).
  Hooks: [data-component="StageRail"], [data-station=<key>][data-paused][data-tone], [data-wire=<key>][data-flow].
-->
<script lang="ts" module>
  /** The station the current rule sat on last, so the next stage page's rule travels from there; dealt once. */
  let last: { left: number; width: number } | null = null;
  const session = { dealt: false };
</script>

<script lang="ts">
  import type { RailStage, FlowKey } from '#lib/screens/stages/api';
  import { MAIN, SIDE, stepOf, stationFigure, stateWord } from '#lib/screens/stages/flow';
  import Glyph from './Glyph.svelte';
  import Skeleton from './Skeleton.svelte';

  let { stages, current, variant = 'strip' }: { stages: RailStage[] | null | undefined; current?: FlowKey; variant?: 'strip' | 'hero' } = $props();
  const by = $derived(new Map((stages ?? []).map((s) => [s.key, s])));
  const main = $derived(MAIN.map((m) => by.get(m.key)).filter((s): s is RailStage => !!s));
  const sides = $derived(SIDE.map((k) => by.get(k)).filter((s): s is RailStage => !!s));
  const deal = !session.dealt;
  session.dealt = true;

  /** The wire into a stage: flowing while work waits or runs there, piled while it is paused with work waiting. */
  const wire = (s: RailStage): 'flow' | 'held' | 'still' => {
    const n = (s.waiting ?? 0) + s.running;
    if ((s.paused || s.held) && (s.waiting ?? 0) > 0) return 'held';
    if (!s.paused && !s.held && n > 0) return 'flow';
    return 'still';
  };
  /** The hero's second line: today's flow through the stage (Find new: the week), never what the figure already says. */
  const today = (s: RailStage) => {
    if (s.key === 'find') return `${s.week.in} this week`;
    const bits = [`${s.today.in} ${s.words.in} today`];
    if (s.today.passed !== null && s.words.passed) bits.push(`${s.today.passed} ${s.words.passed}`);
    if (s.today.dropped !== null && s.words.dropped) bits.push(`${s.today.dropped} ${s.words.dropped}`);
    return bits.join(', ');
  };
  const label = (s: RailStage) => {
    const f = stationFigure(s);
    const st = stateWord(s);
    return `${s.label}: ${f.n} ${f.caption}, ${st.word.toLowerCase()}`;
  };

  let list = $state<HTMLOListElement>();
  let rule = $state<{ left: number; width: number } | null>(null);
  let travel = $state(false);
  $effect(() => {
    void current; void main.length;
    if (!list || variant !== 'strip') return;
    const a = list.querySelector<HTMLElement>('[data-station][data-current]');
    if (!a) return;
    const box0 = list.getBoundingClientRect(), r = a.getBoundingClientRect();
    const here = { left: r.left - box0.left, width: r.width };
    const from = last;
    last = here;
    // keep the current station in view on a phone strip without moving the page
    const box = list.parentElement;
    if (box && box.scrollWidth > box.clientWidth) box.scrollLeft = Math.max(0, here.left - (box.clientWidth - here.width) / 2);
    if (from && (from.left !== here.left || from.width !== here.width)) {
      rule = from; travel = false;
      requestAnimationFrame(() => requestAnimationFrame(() => { travel = true; rule = here; }));
    } else rule = here;
  });
</script>

{#snippet station(s: RailStage, n: number | null)}
  {@const f = stationFigure(s)}
  {@const st = stateWord(s)}
  <a class="st fx-card" href={stepOf(s.key).path} aria-current={s.key === current ? 'page' : undefined} aria-label={label(s)}
    data-station={s.key} data-current={s.key === current ? '' : undefined} data-paused={st.tone === 'paused' ? '' : undefined} data-tone={st.tone}>
    <span class="top">
      <span class="ix t-micro">{n === null ? '' : String(n).padStart(2, '0')}</span>
      <span class="state t-micro" data-tone={st.tone}>
        {#if st.tone === 'paused'}<Glyph name="pause" />{:else if st.tone === 'held'}<Glyph name="circle-minus" />{:else if st.tone === 'live'}<span class="live" aria-hidden="true"></span>{/if}
        {st.word}
      </span>
    </span>
    <span class="name">{s.label}</span>
    <span class="fig"><span class="t-data n" data-figure>{f.n}</span><span class="t-caption cap">{f.caption}</span></span>
    {#if variant === 'hero'}<span class="t-caption line" data-today>{today(s)}</span>{/if}
  </a>
{/snippet}

<nav class="rail" class:hero={variant === 'hero'} class:deal aria-label="Research stages" data-component="StageRail" data-variant={variant}>
  {#if !stages}
    <Skeleton lines={2} />
  {:else}
    <div class="scroll">
      <ol class="flow" bind:this={list} style:--n={main.length}>
        {#each main as s, i (s.key)}
          <li style:--i={i}>
            <span class="node" aria-hidden="true" data-node={s.key}></span>
            {#if i > 0}
              {@const w = wire(s)}
              <span class="wire" aria-hidden="true" data-wire={s.key} data-flow={w}>
                <span class="track"></span>
                {#if w === 'flow'}{#each [0, 1, 2] as k (k)}<span class="run" style:--k={k}><i></i></span>{/each}{/if}
                {#if w === 'held'}{#each [0, 1, 2] as k (k)}<i class="pile" style:--k={k}></i>{/each}{/if}
                {#if w === 'held'}<b class="stop"></b>{/if}
              </span>
            {/if}
            {@render station(s, i + 1)}
          </li>
        {/each}
        {#each sides as side, j (side.key)}
          <li class="aside" class:next={j > 0} style:--i={main.length + j}>
            {#if j === 0}<span class="beside t-micro" aria-hidden="true">Beside the flow</span>{/if}
            {@render station(side, null)}
          </li>
        {/each}
        {#if rule}<li class="rule" class:travel aria-hidden="true" style:--x={`${rule.left}px`} style:--w={rule.width}></li>{/if}
      </ol>
    </div>
  {/if}
</nav>

<style>
  .rail { --gap: var(--size-6); --st-w: 132px; position: relative; min-width: 0; }
  .scroll { overflow-x: auto; scrollbar-width: none; padding: var(--size-2) var(--size-1) var(--size-3); margin: 0 calc(-1 * var(--size-1)); }
  .scroll::-webkit-scrollbar { display: none; }
  .flow { position: relative; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(var(--st-w), 1fr); gap: var(--gap); margin: 0; padding: 0; list-style: none; min-width: max-content; }
  @media (--bp-desk) { .flow { min-width: 0; grid-auto-columns: minmax(0, 1fr); } .scroll { overflow-x: visible; } }
  li { position: relative; display: grid; min-width: 0; }

  /* The station: a print card that lifts on hover (fx-card), its top rule ink when it is the page you are on. */
  .st { display: grid; align-content: start; gap: 2px; min-width: 0; padding: var(--size-3) var(--size-3) var(--size-3); border-radius: var(--radius-md); color: var(--fg); text-decoration: none; }
  .top { display: flex; align-items: center; justify-content: space-between; gap: var(--size-2); }
  .ix { color: var(--fg-muted); font-family: var(--font-mono); letter-spacing: var(--tracking-label); }
  .state { display: inline-flex; align-items: center; gap: 4px; color: var(--fg-muted); font-family: var(--font-mono); letter-spacing: var(--tracking-label); text-transform: uppercase; white-space: nowrap; }
  .state[data-tone="paused"], .state[data-tone="held"] { padding: 1px 6px; border-radius: var(--radius-pill); background: var(--bg-warning); color: var(--fg-warning-strong); }
  .state[data-tone="off"] { color: var(--fg-muted); }
  .state[data-tone="live"] { color: var(--fg); }
  .state :global(.glyph) { width: 12px; height: 12px; }
  .live { width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--fg-success); }
  .name { margin-top: var(--size-1); font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .fig { display: grid; min-width: 0; }
  .n { font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; letter-spacing: var(--tracking-h2); }
  .cap { color: var(--fg-muted); text-wrap: balance; }
  .line { margin-top: var(--size-1); color: var(--fg-muted); text-wrap: pretty; }
  .st[data-paused]::after { background: repeating-linear-gradient(135deg, var(--bg-warning) 0 5px, var(--bg-app) 5px 11px); box-shadow: inset 0 0 0 1px var(--border-warning); }
  .st[data-tone="off"] .n { color: var(--fg-muted); }

  /* The current station's 2 px ink rule, travelling from the last stage page's station. */
  .rule { position: absolute; left: 0; top: 0; width: 1px; height: 2px; background: var(--fg); transform-origin: left; translate: var(--x) 0; scale: var(--w) 1; pointer-events: none; }
  .rule.travel { transition: translate 300ms var(--ease-studio), scale 300ms var(--ease-studio); }

  /* The conveyor: a node under each station and a wire from the last station's node to this one's. */
  .flow { padding-bottom: var(--size-5); }
  .node { position: absolute; left: 50%; bottom: calc(-1 * var(--size-3) - 4px); width: 8px; height: 8px; margin-left: -4px; border-radius: var(--radius-pill); background: var(--bg-app); box-shadow: inset 0 0 0 2px var(--border); z-index: 1; }
  li:has(> [data-current]) > .node { box-shadow: inset 0 0 0 2px var(--fg); }
  .wire { position: absolute; bottom: calc(-1 * var(--size-3) - 3px); right: 50%; width: calc(100% + var(--gap)); height: 6px; overflow: hidden; }
  .wire .track { position: absolute; left: 4px; right: 4px; top: 2px; height: 2px; background: var(--border); }
  .run { position: absolute; inset: 0 4px; }
  .run i, .pile { position: absolute; left: 0; top: 0; width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--fg); }
  .run i { opacity: 0; }
  .pile { left: auto; right: calc(8px + var(--k) * 8px); opacity: calc(1 - var(--k) * 0.25); }
  .wire[data-flow="held"] .track { background: var(--border-warning); }
  .stop { position: absolute; right: 4px; top: -2px; width: 2px; height: 10px; background: var(--fg-warning); }

  /* Portfolio jobs, beside the flow: a dashed rule and a label instead of a wire. */
  .aside { padding-left: var(--size-4); border-left: 1px dashed var(--border); }
  /* A second side stage sits in the same dashed bay: no second rule, no second label. */
  .aside.next { padding-left: 0; border-left: 0; }
  .beside { position: absolute; top: calc(-1 * var(--size-2)); left: var(--size-4); color: var(--fg-muted); font-family: var(--font-mono); letter-spacing: var(--tracking-label); text-transform: uppercase; translate: 0 -50%; white-space: nowrap; }

  /* Hero (the Research landing): bigger stations with their line; on a phone one column with the wires running down. */
  .hero { --st-w: 148px; }
  .hero .st { padding: var(--size-4) var(--size-3); }
  .hero .n { font-size: var(--text-h1); line-height: var(--text-h1-lh); }
  @media (width < 640px) {
    .hero .scroll { overflow: visible; padding: 0; margin: 0; }
    .hero .flow { grid-auto-flow: row; grid-auto-columns: auto; grid-template-columns: minmax(0, 1fr); gap: var(--size-4); min-width: 0; }
    .hero .flow { padding: 0 0 0 var(--size-5); }
    .hero .node { left: calc(-1 * var(--size-5) + 3px); top: 50%; bottom: auto; margin: -4px 0 0; }
    .hero .wire { left: calc(-1 * var(--size-5) + 4px); right: auto; bottom: 50%; width: 6px; height: calc(100% + var(--size-4)); }
    .hero .wire .track { left: 2px; right: auto; top: 4px; bottom: 4px; width: 2px; height: auto; }
    .hero .run { inset: 4px 0; }
    .hero .pile { right: auto; left: 0; top: auto; bottom: calc(8px + var(--k) * 8px); }
    .hero .stop { right: auto; left: -2px; top: auto; bottom: 4px; width: 10px; height: 2px; }
    .hero .aside { padding-left: 0; padding-top: var(--size-4); border-left: 0; border-top: 1px dashed var(--border); margin-top: var(--size-2); }
    .hero .aside.next { padding-top: 0; border-top: 0; margin-top: 0; }
    .hero .beside { top: 0; left: 0; translate: 0 -50%; padding-right: var(--size-2); background: var(--bg-app); }
    .hero .st { grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-3); }
    .hero .top, .hero .name, .hero .line { grid-column: 1; }
    .hero .fig { grid-column: 2; grid-row: 1 / span 3; align-self: center; justify-items: end; text-align: right; }
  }

  @media (prefers-reduced-motion: no-preference) {
    .run { animation: stg-flow-x 2400ms calc(var(--k) * -800ms) linear infinite; }
    .run i { animation: stg-fade 2400ms calc(var(--k) * -800ms) linear infinite; }
    .pile { animation: stg-pile 360ms calc(300ms + var(--k) * 90ms) var(--ease-spring) backwards; }
    .live { animation: dot-pulse 1200ms var(--ease-in-place) infinite alternate; }
    .deal li { animation: stg-in 420ms calc(var(--i) * 60ms) var(--ease-studio) backwards; }
    @media (width < 640px) { .hero .run { animation-name: stg-flow-y; } }
  }
  @keyframes -global-stg-flow-x { from { translate: 0 0; } to { translate: calc(100% - 6px) 0; } }
  @keyframes -global-stg-flow-y { from { translate: 0 0; } to { translate: 0 calc(100% - 6px); } }
  @keyframes -global-stg-fade { 0% { opacity: 0; } 12% { opacity: 1; } 88% { opacity: 1; } 100% { opacity: 0; } }
  @keyframes -global-stg-pile { from { translate: -14px 0; opacity: 0; } }
  @keyframes -global-stg-in { from { opacity: 0; translate: 0 10px; } }
</style>
