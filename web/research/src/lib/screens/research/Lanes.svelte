<!--
  Lanes: a time stage (Deep dives by outcome, AI sessions by AI). One lane per key, a mono time axis, each item a
  mark from its start to its finish (at least 4 px wide), tone from its outcome (ink done, danger failed, warning
  waiting, muted other). Hover tips the mark; click picks it (ink outline and a halo that breathes when idle);
  the newest mark carries a small live tick while anything is in progress. Changing set (setKey) slides marks in
  from the side you went to. Zoom by range: the screen passes the domain.
  Props: lanes ({ key, label, n }), marks ({ id, lane, start, end, tone, tip }), domain [t0, t1] (ms), picked,
  dir, setKey, label, onpick(id), onopen(id).
-->
<script lang="ts">
  import { cubicIn } from 'svelte/easing';
  import { motion } from '#lib/motion.svelte';
  export type Mark = { id: string; lane: string; start: number; end: number; tone: 'done' | 'failed' | 'waiting' | 'other'; tip: string };
  let { lanes, marks, domain, picked = null, dir = 1, setKey = '', label, onpick, onopen }: {
    lanes: { key: string; label: string; n: number }[]; marks: Mark[]; domain: [number, number]; picked?: string | null; dir?: number; setKey?: string;
    label: string; onpick: (id: string) => void; onopen?: (id: string) => void;
  } = $props();

  let width = $state(720);
  const L = 148, R = 12, TOP = 8, AXIS = 28, BAR = 8, GAP = 4, PADV = 12;
  const iw = $derived(Math.max(120, width - L - R));
  const x = (t: number) => L + ((t - domain[0]) / Math.max(1, domain[1] - domain[0])) * iw;
  const visible = $derived(marks.filter((m) => m.end >= domain[0] && m.start <= domain[1] && lanes.some((l) => l.key === m.lane)));
  // Overlapping marks in a lane stack on sub-rows (greedy, in start order), so none hides another.
  const packed = $derived.by(() => {
    const row: Record<string, number> = {};
    const depth: Record<string, number> = {};
    const ends: Record<string, number[]> = {};
    for (const m of [...visible].sort((a, b) => a.start - b.start)) {
      const e = (ends[m.lane] ??= []);
      const x0 = x(m.start), x1 = Math.max(x0 + 4, x(m.end));
      let i = e.findIndex((end) => end + 2 <= x0);
      if (i < 0) { i = e.length; e.push(x1); } else e[i] = x1;
      row[m.id] = i;
      depth[m.lane] = Math.max(depth[m.lane] ?? 1, i + 1);
    }
    return { row, depth };
  });
  const laneH = (k: string) => Math.max(40, PADV * 2 + (packed.depth[k] ?? 1) * (BAR + GAP) - GAP);
  const laneTop = (k: string) => TOP + lanes.slice(0, lanes.findIndex((l) => l.key === k)).reduce((a, l) => a + laneH(l.key), 0);
  const plotH = $derived(lanes.reduce((a, l) => a + laneH(l.key), 0));
  const height = $derived(TOP + plotH + AXIS);
  const laneY = (k: string) => laneTop(k);
  const pad = (n: number) => String(n).padStart(2, '0');
  const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  const ticks = $derived.by(() => {
    const span = domain[1] - domain[0];
    const steps = [5 * 60e3, 15 * 60e3, 3600e3, 3 * 3600e3, 6 * 3600e3, 12 * 3600e3, 86400e3];
    const step = steps.find((s) => span / s <= 8) ?? 86400e3;
    const out: { t: number; label: string }[] = [];
    for (let t = Math.ceil(domain[0] / step) * step; t <= domain[1]; t += step) {
      const d = new Date(t);
      out.push({ t, label: step >= 86400e3 || (d.getUTCHours() === 0 && d.getUTCMinutes() === 0) ? `${DAYS[d.getUTCDay()]} ${d.getUTCDate()}` : `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}` });
    }
    return out;
  });
  let hover = $state<Mark | null>(null);
  function enter(_n: Element) {
    if (motion.reduced) return { duration: 0 };
    return { duration: 420, css: (t: number) => { const e = 1 + 2.2 * (t - 1) ** 3 + 1.2 * (t - 1) ** 2; return `opacity: ${Math.min(1, t * 2)}; transform: translateX(${(1 - e) * dir * 40}px);`; } };
  }
  function leave(_n: Element) {
    if (motion.reduced) return { duration: 0 };
    return { duration: 200, easing: cubicIn, css: (t: number, u: number) => `opacity: ${t}; transform: translateX(${-u * dir * 40}px);` };
  }
</script>

<div class="lanes" data-component="Lanes" bind:clientWidth={width}>
  <svg viewBox={`0 0 ${Math.max(width, 280)} ${height}`} width={Math.max(width, 280)} {height} role="group" aria-label={label}>
    <g aria-hidden="true">
      {#each lanes as l (l.key)}
        <line class="ln" x1="0" x2={L + iw} y1={laneTop(l.key) + laneH(l.key)} y2={laneTop(l.key) + laneH(l.key)} />
        <text class="lb" x="0" y={laneTop(l.key) + 24}>{l.label}</text>
        <text class="n" x={L - 12} y={laneTop(l.key) + 24} text-anchor="end">{l.n}</text>
      {/each}
      {#each ticks as t (t.t)}
        <line class="tk" x1={x(t.t)} x2={x(t.t)} y1={TOP} y2={TOP + plotH} />
        <text class="tl" x={x(t.t)} y={height - 8} text-anchor="middle">{t.label}</text>
      {/each}
    </g>
    {#key setKey}
      <g in:enter out:leave>
        {#each visible as m (m.id)}
          {@const x0 = Math.max(L, x(m.start))}
          {@const w = Math.max(4, Math.min(L + iw, x(m.end)) - x0)}
          {@const y = laneY(m.lane) + PADV + (packed.row[m.id] ?? 0) * (BAR + GAP)}
          <g class="mk" data-tone={m.tone} data-picked={m.id === picked ? '' : undefined}>
            {#if m.id === picked}<rect class="halo" x={x0 - 4} y={y - 4} width={w + 8} height={BAR + 8} rx="4" />{/if}
            <rect class="bar" x={x0} {y} width={w} height={BAR} rx="2" role="button" tabindex="-1" aria-label={m.tip}
              onpointerenter={() => (hover = m)} onpointerleave={() => (hover = null)} onclick={() => onpick(m.id)} ondblclick={() => onopen?.(m.id)}
              onkeydown={(e) => { if (e.key === 'Enter') onopen?.(m.id); }} />
          </g>
        {/each}
      </g>
    {/key}
  </svg>
  {#if hover}
    <div class="tip t-caption" role="tooltip" style:left={`${Math.max(L, x(hover.start))}px`} style:top={`${laneY(hover.lane) + 6}px`}>{hover.tip}</div>
  {/if}
</div>

<style>
  .lanes { position: relative; width: 100%; user-select: none; }
  svg { display: block; overflow: visible; }
  .ln { stroke: var(--border-subtle); }
  .tk { stroke: var(--border-subtle); stroke-dasharray: 2 3; }
  .lb { font-family: var(--font-sans); font-size: var(--text-secondary); fill: var(--fg); }
  .n, .tl { font-family: var(--font-mono); font-size: var(--text-micro); fill: var(--fg-muted); }
  .bar { fill: var(--fg-muted); cursor: default; }
  .mk[data-tone="done"] .bar { fill: var(--fg); }
  .mk[data-tone="failed"] .bar { fill: var(--fg-danger); }
  .mk[data-tone="waiting"] .bar { fill: var(--fg-warning); }
  .mk[data-picked] .bar { stroke: var(--fg); stroke-width: 2; }
  .bar:hover { stroke: var(--fg); stroke-width: 2; }
  .halo { fill: var(--fg); opacity: .12; transform-box: fill-box; transform-origin: center; }
  :global([data-idle]) .halo { animation: breathe 2400ms var(--ease-in-place) infinite; }
  @media (prefers-reduced-motion: reduce) { :global([data-idle]) .halo { animation: none; } }
  .tip { position: absolute; z-index: 2; translate: 0 calc(-100% - 6px); padding: var(--size-1) var(--size-2); border-radius: var(--radius-md); background: var(--tooltip-bg); color: var(--tooltip-fg); white-space: nowrap; pointer-events: none; }
</style>
