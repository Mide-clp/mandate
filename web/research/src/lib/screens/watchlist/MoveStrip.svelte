<!--
  MoveStrip: the Watchlists stage (interaction-feel: one object you touch). Every coin with a live price is a dot on
  one line, placed by its move since it was added, on a compressed scale (sign times log of one plus the move over
  ten) so a coin at -98% and one at +600% both fit without squashing the ones near zero. Dots stack into three lanes
  when they would touch. The leader and the laggard carry their names; any dot names itself on hover or focus.
  A click or Enter opens that coin; Left and Right step along the line in order of move, Home and End jump to the
  ends. At rest after 1.8 s still, the leader's ring breathes (:root[data-idle]); reduced motion holds it still.
  Props: rows ({ id, name, move }[], best first), onopen(id), label.
  Hooks: [data-strip-dot={id}], [data-strip-tick].
-->
<script lang="ts">
  import { pct } from './words';
  type Row = { id: string; name: string; move: number };
  let { rows, onopen, label }: { rows: Row[]; onopen: (id: string) => void; label: string } = $props();

  let width = $state(0);
  const f = (x: number) => Math.sign(x) * Math.log1p(Math.abs(x) / 10);
  const dom = $derived.by(() => {
    const xs = rows.map((r) => f(r.move));
    let lo = Math.min(f(-20), ...xs), hi = Math.max(f(20), ...xs);
    const pad = (hi - lo) * 0.06;
    lo -= pad; hi += pad;
    return { lo, hi };
  });
  const at = (x: number) => ((f(x) - dom.lo) / (dom.hi - dom.lo)) * 100;
  const CANDIDATES = [-99, -90, -75, -50, -25, -10, 0, 10, 25, 50, 100, 200, 500, 1000, 2500, 10000];
  /** Ticks that fit the domain, at least 56 px apart (fewer on a phone). */
  const ticks = $derived.by(() => {
    const inside = CANDIDATES.filter((t) => f(t) >= dom.lo && f(t) <= dom.hi);
    const out: number[] = [];
    let last = -Infinity;
    for (const t of inside) { const px = (at(t) / 100) * (width || 600); if (t === 0 || px - last >= 56) { out.push(t); last = px; } }
    if (!out.includes(0)) out.push(0);
    return out.sort((a, b) => a - b);
  });
  /** Lanes: walk left to right, put each dot in the first lane whose last dot is at least 24 px away. */
  const placed = $derived.by(() => {
    const byX = [...rows].sort((a, b) => a.move - b.move);
    const lanes: number[] = [-Infinity, -Infinity, -Infinity, -Infinity];
    return byX.map((r) => {
      const x = at(r.move), px = (x / 100) * (width || 600);
      let lane = lanes.findIndex((l) => px - l >= 24);
      if (lane < 0) lane = lanes.indexOf(Math.min(...lanes));
      lanes[lane] = px;
      return { ...r, x, lane };
    });
  });
  const leader = $derived(rows[0]?.id ?? null);
  const laggard = $derived(rows.length > 1 ? rows[rows.length - 1].id : null);
  let hot = $state<string | null>(null);
  /** Roving tab stop: one dot in the tab order, the last one focused (the leader at first). */
  let cur = $state(-1);
  const stop = $derived(cur >= 0 && cur < placed.length ? cur : placed.length - 1);

  function key(e: KeyboardEvent, i: number) {
    const n = placed.length;
    const go = (j: number) => { e.preventDefault(); (document.querySelector(`[data-strip-dot="${placed[(j + n) % n].id}"]`) as HTMLElement | null)?.focus(); };
    if (e.key === 'ArrowRight') go(i + 1);
    else if (e.key === 'ArrowLeft') go(i - 1);
    else if (e.key === 'Home') go(0);
    else if (e.key === 'End') go(n - 1);
  }
</script>

<div class="strip" role="group" aria-label={label} data-component="MoveStrip" bind:clientWidth={width}>
  <div class="track">
    {#each ticks as t (t)}
      <span class="tick" class:zero={t === 0} style:left={`${at(t)}%`} data-strip-tick={t}><span class="t-micro tl">{t === 0 ? 'added' : pct(t).replace('.0%', '%')}</span></span>
    {/each}
    {#each placed as p, i (p.id)}
      <button type="button" class="dot" class:lead={p.id === leader} class:up={p.move > 0.05} class:down={p.move < -0.05}
        style:left={`${p.x}%`} style:--lane={p.lane} data-strip-dot={p.id} tabindex={i === stop ? 0 : -1}
        aria-label={`${p.name}, ${pct(p.move)} since added. Open.`}
        onclick={() => onopen(p.id)} onkeydown={(e) => key(e, i)}
        onpointerenter={() => (hot = p.id)} onpointerleave={() => (hot = hot === p.id ? null : hot)} onfocus={() => { hot = p.id; cur = i; }} onblur={() => (hot = hot === p.id ? null : hot)}>
        <span class="ring" aria-hidden="true"></span>
      </button>
    {/each}
    {#each placed.filter((p) => p.id === leader || p.id === laggard || p.id === hot) as p (p.id)}
      <span class="name t-micro" class:hot={p.id === hot} class:flip={p.x > 82} class:flop={p.x < 18} style:left={`${p.x}%`} aria-hidden="true">{p.name} {pct(p.move)}</span>
    {/each}
  </div>
</div>

<style>
  .strip { position: relative; padding: var(--size-8) 0 var(--size-6); min-width: 0; }
  .track { position: relative; height: 112px; border-bottom: 1px solid var(--fg); }
  .tick { position: absolute; bottom: -1px; height: 100%; width: 0; border-left: 1px dashed var(--border-subtle); }
  .tick.zero { border-left: 1px solid var(--fg); }
  .tl { position: absolute; bottom: calc(-1 * var(--size-5)); translate: -50% 0; color: var(--fg-muted); }
  .tick.zero .tl { color: var(--fg); }
  .dot { position: absolute; bottom: calc(4px + var(--lane) * 24px); width: var(--size-6); height: var(--size-6); margin-left: calc(var(--size-6) / -2); padding: 0; border: 0; border-radius: var(--radius-pill); background: transparent; cursor: pointer; }
  .dot::before { content: ""; position: absolute; inset: 7px; border-radius: inherit; background: var(--fg); box-shadow: 0 0 0 2px var(--bg-app); }
  .dot.up::before { background: var(--fg-success); }
  .dot.down::before { background: var(--fg-danger); }
  .ring { position: absolute; inset: 3px; border-radius: var(--radius-pill); border: 1px solid var(--fg); opacity: 0; }
  .dot.lead .ring { opacity: 0.5; }
  @media (hover: hover) { .dot:hover::before { scale: 1.35; } .dot:hover .ring { opacity: 1; } }
  .dot:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
  .name { position: absolute; top: 0; translate: -50% 0; padding: 0 4px; background: var(--bg-app); color: var(--fg-muted); pointer-events: none; z-index: 1; }
  .name::after { content: ""; position: absolute; left: 50%; top: 100%; height: var(--size-2); border-left: 1px solid var(--border-subtle); }
  .name.hot { color: var(--fg); z-index: 2; }
  .name.flip { translate: -100% 0; }
  .name.flip::after { left: auto; right: 0; }
  .name.flop { translate: 0 0; }
  .name.flop::after { left: 0; }
  @media (prefers-reduced-motion: no-preference) {
    .dot::before { transition: scale var(--motion-fast) var(--ease-enter); }
    :global(:root[data-idle]) .dot.lead .ring { animation: wl-breathe 2400ms var(--ease-in-place) infinite; }
  }
  @keyframes -global-wl-breathe { 0%, 100% { scale: 1; opacity: 0.5; } 50% { scale: 1.6; opacity: 0; } }
</style>
