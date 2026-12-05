<!--
  BasketChart: a theme's 90 days on its own page: the basket (every member equal weighted, over the theme's benchmark:
  BTC for coins, SPY for stocks) and its leader (over the same), both indexed to 100 on the first day, against the dashed
  rule at 100 that means "level with" the benchmark. It answers
  the theme's question in one look: is the whole basket moving, or only the leader? The leader's line is the accent,
  the basket's is ink; each ends in a dot with its move printed beside it, so neither line is told apart by colour
  alone. Draw (charts skill, signature motion): the basket inks in from the left, the leader follows 160 ms behind it,
  as the leader runs ahead of the pack; once per theme per session, never on refetch, formed under reduced motion.
  Props: points ({ day, basket, leader }[]), leader (the leader's symbol), key (the theme id for the draw-once memory),
  bench (BTC or SPY, default BTC).
  Hooks: [data-component="BasketChart"][data-drawn], [data-series="basket"|"leader"].
-->
<script lang="ts" module>
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const drawn = new Set<string>();
</script>

<script lang="ts">
  import { onMount } from 'svelte';
  import { motion } from '#lib/motion.svelte';
  import type { BasketPoint } from '#lib/screens/themes/api';
  let { points, leader, key, bench = 'BTC' }: { points: BasketPoint[]; leader?: string | null; key: string; bench?: string } = $props();
  const W = 640, H = 220, PL = 8, PR = 8, PT = 14, PB = 14;
  const vals = $derived(points.flatMap((p) => [p.basket, p.leader]).filter((v): v is number => v !== null && Number.isFinite(v)));
  const lo = $derived(Math.min(100, ...vals));
  const hi = $derived(Math.max(100, ...vals));
  const x = (i: number) => PL + (i * (W - PL - PR)) / Math.max(1, points.length - 1);
  const y = (v: number) => PT + (H - PT - PB) * (1 - (v - lo) / (hi - lo || 1));
  const path = (k: 'basket' | 'leader') => {
    let d = '', pen = false;
    points.forEach((p, i) => {
      const v = p[k];
      if (v === null || !Number.isFinite(v)) { pen = false; return; }
      d += `${pen ? 'L' : 'M'}${x(i).toFixed(1)},${y(v).toFixed(1)}`;
      pen = true;
    });
    return d;
  };
  const lastOf = (k: 'basket' | 'leader') => { for (let i = points.length - 1; i >= 0; i--) { const v = points[i][k]; if (v !== null && Number.isFinite(v)) return { i, v }; } return null; };
  const bEnd = $derived(lastOf('basket'));
  const lEnd = $derived(leader ? lastOf('leader') : null);
  const move = (v: number) => `${v >= 100 ? '+' : ''}${Math.round(v - 100)}%`;
  const fmt = (d: string) => { const t = new Date(`${d}T00:00:00Z`); return `${t.getUTCDate()} ${['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][t.getUTCMonth()]}`; };
  const label = $derived(points.length > 1
    ? `Over ${points.length} days against ${bench}: the basket ${bEnd ? move(bEnd.v) : 'n/a'}${lEnd && leader ? `, ${leader} ${move(lEnd.v)}` : ''}. 100 is level with ${bench}.`
    : '');
  const pct = (v: number) => `${((y(v) / H) * 100).toFixed(2)}%`;
  let state = $state<'formed' | 'drawing'>('formed');
  onMount(() => {
    if (points.length < 2 || motion.reduced || document.documentElement.dataset.input === 'keyboard' || drawn.has(key)) return;
    drawn.add(key);
    state = 'drawing';
  });
</script>

{#if points.length > 1}
  <figure class="bc" data-component="BasketChart" data-drawn={state}>
    <div class="plot">
      <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" role="img" aria-label={label}>
        <line class="par" x1="0" x2={W} y1={y(100)} y2={y(100)} />
        {#if leader}<path class="ln leader" d={path('leader')} pathLength="1" data-series="leader" />{/if}
        <path class="ln basket" d={path('basket')} pathLength="1" data-series="basket" />
      </svg>
      <span class="par-label t-micro" style:top={pct(100)} aria-hidden="true">level with {bench}</span>
      {#if lEnd && leader}<span class="end leader-end" style:top={pct(lEnd.v)} aria-hidden="true"><i></i><b class="t-data">{leader} {move(lEnd.v)}</b></span>{/if}
      {#if bEnd}<span class="end basket-end" style:top={pct(bEnd.v)} aria-hidden="true"><i></i><b class="t-data">Basket {move(bEnd.v)}</b></span>{/if}
    </div>
    <figcaption class="t-caption cap" aria-hidden="true"><span>{fmt(points[0].day)}</span><span>{fmt(points[points.length - 1].day)}</span></figcaption>
  </figure>
{:else}
  <p class="t-secondary none" data-component="BasketChart">No price history yet. The daily scan backfills a year for every coin or stock it looks at.</p>
{/if}

<style>
  .bc { margin: 0; display: grid; gap: var(--size-2); }
  .plot { position: relative; height: 220px; margin-right: 112px; }
  svg { display: block; width: 100%; height: 100%; overflow: visible; }
  .par { stroke: var(--border); stroke-width: 1; stroke-dasharray: 3 4; vector-effect: non-scaling-stroke; }
  .ln { fill: none; stroke-linejoin: round; stroke-linecap: round; vector-effect: non-scaling-stroke; }
  .basket { stroke: var(--fg); stroke-width: 2.25; }
  .leader { stroke: var(--chart-5); stroke-width: 1.5; }
  .par-label { position: absolute; right: 0; translate: 0 30%; padding-left: var(--size-1); color: var(--fg-muted); background: var(--bg-app); }
  .end { position: absolute; left: 100%; display: inline-flex; align-items: center; gap: 6px; translate: -4px -50%; white-space: nowrap; }
  .end i { width: 8px; height: 8px; border-radius: var(--radius-pill); flex: none; }
  .basket-end i { background: var(--fg); }
  .leader-end i { background: var(--chart-5); box-shadow: 0 0 0 2px var(--bg-app); }
  .end b { font-weight: 500; }
  .cap { display: flex; justify-content: space-between; margin-right: 112px; color: var(--fg-muted); }
  .none { margin: 0; color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) {
    [data-drawn="drawing"] .ln { stroke-dasharray: 1; animation: thm-draw 1100ms var(--ease-studio) both; }
    [data-drawn="drawing"] .leader { animation-delay: 160ms; }
    [data-drawn="drawing"] .end { animation: thm-land 360ms 980ms var(--ease-spring) both; }
    [data-drawn="drawing"] .leader-end { animation-delay: 1100ms; }
  }
</style>
