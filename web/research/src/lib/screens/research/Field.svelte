<!--
  Field: a two-axis stage of dots (Research: evidence score against chance; New finds: money locked against its
  7 day change). Each point arrives already placed on 0 to 1 axes by the screen, so the field draws, it does not
  compute scales. Hairline grid, mono tick labels, axis names in the corners. A dot: size from `r`, fill from tone
  (ink, ring, muted, hollow); hover shows a tip, click picks it, the picked dot is ink with a halo that breathes when
  the stage is idle (data-idle on the Stage frame), the compared dot carries a second ring. Names print beside
  dots when `names` is on (always for the picked and compared ones). Points past an edge sit on it with an arrow.
  Switching sets (`setKey`) is direction-aware: the old dots slide out the way you came from, the new ones arrive
  from the other side with a slight overshoot. Zoom moves dots by a transform transition. Keyboard: the field is
  one tab stop; Left and Right (or [ and ]) step the pick through `order`; Enter opens.
  zone (optional) shades the band from `zone.from` to the right edge with a label, so the region that matters
  (Research: 5 in 10 or better) reads at a glance; it fades in once with the set.
  Props: points, xTicks, yTicks ({ at, label }), xName, yName, picked, compared, names, dir, setKey, height, label,
  zone ({ from, label }), onpick(id), onopen(id).
-->
<script lang="ts">
  import { cubicIn } from 'svelte/easing';
  import { motion } from '#lib/motion.svelte';

  export type Point = { id: string; nx: number; ny: number; r?: number; label: string; tone?: 'ink' | 'ring' | 'muted' | 'hollow'; tip: string };
  let { points, xTicks, yTicks, xName, yName, picked = null, compared = null, names = false, dir = 1, setKey = '', height = 360, label, zone, onpick, onopen }: {
    points: Point[]; xTicks: { at: number; label: string }[]; yTicks: { at: number; label: string }[]; xName: string; yName: string;
    picked?: string | null; compared?: string | null; names?: boolean; dir?: number; setKey?: string; height?: number; label: string;
    zone?: { from: number; label: string }; onpick: (id: string) => void; onopen?: (id: string) => void;
  } = $props();

  let width = $state(720);
  const pad = { l: 44, r: 16, t: 14, b: 30 };
  const W = $derived(Math.max(240, width));
  const iw = $derived(W - pad.l - pad.r);
  const ih = $derived(height - pad.t - pad.b);
  const cl = (v: number) => Math.max(0, Math.min(1, v));
  const px = (p: Point) => pad.l + cl(p.nx) * iw;
  const py = (p: Point) => pad.t + (1 - cl(p.ny)) * ih;
  let hover = $state<Point | null>(null);
  // Draw the picked and compared dots last so they sit on top.
  const drawn = $derived([...points].sort((a, b) => Number(a.id === picked || a.id === compared) - Number(b.id === picked || b.id === compared)));

  const backOut = (t: number) => 1 + 2.2 * (t - 1) ** 3 + 1.2 * (t - 1) ** 2;
  function enter(_n: Element) {
    if (motion.reduced) return { duration: 0 };
    return { duration: 520, css: (t: number) => { const e = backOut(t); return `opacity: ${Math.min(1, t * 2)}; transform: translateX(${(1 - e) * dir * 56}px) scale(${0.94 + 0.06 * Math.min(e, 1.04)});`; } };
  }
  function leave(_n: Element) {
    if (motion.reduced) return { duration: 0 };
    return { duration: 220, easing: cubicIn, css: (t: number, u: number) => `opacity: ${t}; transform: translateX(${-u * dir * 56}px);` };
  }
</script>

<div class="field" data-component="Field" bind:clientWidth={width} style:height={`${height}px`}>
  <svg viewBox={`0 0 ${W} ${height}`} width={W} {height} role="group" aria-label={label}>
    {#if zone}
      <g class="zone" aria-hidden="true">
        <rect x={pad.l + cl(zone.from) * iw} y={pad.t} width={(1 - cl(zone.from)) * iw} height={ih} />
        <text class="an" x={pad.l + cl(zone.from) * iw + 8} y={pad.t + 12}>{zone.label}</text>
      </g>
    {/if}
    <g class="grid" aria-hidden="true">
      {#each yTicks as t (t.at)}
        <line x1={pad.l} x2={W - pad.r} y1={pad.t + (1 - t.at) * ih} y2={pad.t + (1 - t.at) * ih} />
        <text class="tk" x={pad.l - 8} y={pad.t + (1 - t.at) * ih} text-anchor="end" dominant-baseline="middle">{t.label}</text>
      {/each}
      {#each xTicks as t (t.at)}
        <line x1={pad.l + t.at * iw} x2={pad.l + t.at * iw} y1={pad.t} y2={pad.t + ih} />
        <text class="tk" x={pad.l + t.at * iw} y={height - 10} text-anchor="middle">{t.label}</text>
      {/each}
      <line class="axis" x1={pad.l} x2={W - pad.r} y1={pad.t + ih} y2={pad.t + ih} />
      <line class="axis" x1={pad.l} x2={pad.l} y1={pad.t} y2={pad.t + ih} />
      <text class="an" x={W - pad.r} y={pad.t + ih - 8} text-anchor="end">{xName}</text>
      <text class="an" x={pad.l + 8} y={pad.t + 12}>{yName}</text>
    </g>
    {#key setKey}
      <g class="dots" in:enter out:leave>
        {#each drawn as p (p.id)}
          {@const isPick = p.id === picked}
          {@const isCmp = p.id === compared}
          {@const r = p.r ?? 6}
          <g class="pt" style:transform={`translate(${px(p)}px, ${py(p)}px)`} data-point={p.id} data-tone={p.tone ?? 'ink'} data-picked={isPick ? '' : undefined}>
            {#if isPick}<circle class="halo" r={r + 7} />{/if}
            {#if isCmp}<circle class="cmp" r={r + 5} />{/if}
            <circle class="dot" {r} role="button" tabindex="-1" aria-label={p.tip}
              onpointerenter={() => (hover = p)} onpointerleave={() => (hover = hover?.id === p.id ? null : hover)}
              onclick={() => onpick(p.id)} ondblclick={() => onopen?.(p.id)} onkeydown={(e) => { if (e.key === 'Enter') onopen?.(p.id); }} />
            {#if p.ny > 1}<path class="edge" d="M -4 -12 L 0 -17 L 4 -12" />{/if}
            {#if p.nx > 1}<path class="edge" d="M 12 -4 L 17 0 L 12 4" />{/if}
            {#if names || isPick || isCmp}<text class="nm" class:strong={isPick || isCmp} x={p.nx > 0.72 ? -(r + 6) : r + 6} y="4" text-anchor={p.nx > 0.72 ? 'end' : 'start'}>{p.label}</text>{/if}
          </g>
        {/each}
      </g>
    {/key}
  </svg>
  {#if hover}
    <div class="tip t-caption" role="tooltip" style:left={`${px(hover)}px`} style:top={`${py(hover)}px`}>{hover.tip}</div>
  {/if}
</div>

<style>
  .field { position: relative; width: 100%; user-select: none; }
  svg { display: block; overflow: visible; }
  .grid line { stroke: var(--border-subtle); stroke-width: 1; }
  .grid .axis { stroke: var(--fg); }
  .tk { font-family: var(--font-mono); font-size: var(--text-micro); fill: var(--fg-muted); }
  .an { font-family: var(--font-sans); font-size: var(--text-micro); letter-spacing: var(--tracking-label); text-transform: uppercase; fill: var(--fg-muted); }
  .pt { transition: transform 300ms var(--ease-in-place); }
  @media (prefers-reduced-motion: reduce) { .pt { transition: none; } }
  .dot { fill: var(--fg); stroke: var(--bg-app); stroke-width: 1.5; cursor: pointer; }
  .zone rect { fill: var(--fg); opacity: 0.04; }
  @media (prefers-reduced-motion: no-preference) { .zone { animation: rs-zone 600ms var(--ease-studio) backwards; } }
  @keyframes -global-rs-zone { from { opacity: 0; } }
  .pt[data-tone="ring"] .dot { fill: var(--bg-app); stroke: var(--fg); stroke-width: 2; }
  .pt[data-tone="muted"] .dot { fill: var(--fg-muted); }
  .pt[data-tone="hollow"] .dot { fill: transparent; stroke: var(--fg-muted); stroke-width: 1.25; }
  .pt[data-picked] .dot { fill: var(--fg); stroke: var(--bg-app); stroke-width: 2; }
  .dot:hover { stroke: var(--fg); stroke-width: 3; }
  .halo { fill: var(--fg); opacity: .14; transform-box: fill-box; transform-origin: center; }
  :global([data-idle]) .halo { animation: breathe 2400ms var(--ease-in-place) infinite; }
  @keyframes -global-breathe { 50% { opacity: .05; scale: 1.35; } }
  @media (prefers-reduced-motion: reduce) { :global([data-idle]) .halo { animation: none; } }
  .cmp { fill: none; stroke: var(--fg); stroke-width: 1; stroke-dasharray: 3 2; }
  .edge { fill: none; stroke: var(--fg-muted); stroke-width: 1.25; }
  .nm { font-family: var(--font-sans); font-size: var(--text-label); fill: var(--fg-muted); paint-order: stroke; stroke: var(--bg-app); stroke-width: 3px; }
  .nm.strong { fill: var(--fg); font-weight: 500; }
  .tip { position: absolute; z-index: 2; translate: -50% calc(-100% - 14px); padding: var(--size-1) var(--size-2); border-radius: var(--radius-md); background: var(--tooltip-bg); color: var(--tooltip-fg); white-space: nowrap; pointer-events: none; }
</style>
