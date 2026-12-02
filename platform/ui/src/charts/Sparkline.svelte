<!--
  Sparkline: the word-sized score history beside the printed evidence score on the Subject page (component-sparkline,
  geometry from component-micro-chart). Plain SVG 100 by 20, 3 px inner padding, x evenly spaced by synthesis order,
  y domain at least 20 points wide centred on the data, clamped 0 to 100; a failed synthesis (null) breaks the line.
  The latest point is the accent dot. Trace draw (component-signature-motion): on the first mount for this subject in
  the session, a clip rect scales in from the left over 200 ms and the dot lands at 200 to 280 ms; any later mount,
  keyboard arrival or reduced motion renders it formed. One point renders no svg and the caption "first synthesis".
  Shared by platform/ui (decision D23): any series, not only scores. clamp bounds the y domain (default 0 to 100,
  the score case; pass null for prices), minSpan is the narrowest domain drawn, label overrides the accessible
  sentence, width the drawn width in px.
  Props: points (oldest first), key (the subject id that owns the draw-once memory), first (caption text for one
  point), clamp, minSpan, label, width.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { motion } from '../motion/motion.svelte';
  import { drawnOnce } from './draw';
  let { points, key, first = 'first synthesis', clamp = [0, 100], minSpan = 20, label: labelProp, width = 100 }: {
    points: (number | null)[]; key: string; first?: string; clamp?: [number, number] | null; minSpan?: number; label?: string; width?: number;
  } = $props();

  const uid = $props.id();
  const series = $derived(points.slice(-60));
  const values = $derived(series.filter((v): v is number => v !== null && v !== undefined));
  const domain = $derived.by(() => {
    if (!values.length) return [0, 100];
    const lo = Math.min(...values), hi = Math.max(...values);
    const mid = (lo + hi) / 2, half = Math.max(clamp ? minSpan / 2 : Math.abs(mid) * 0.03 || 1, (hi - lo) / 2);
    let a = mid - half, b = mid + half;
    if (!clamp) return [a, b];
    const [c0, c1] = clamp;
    if (a < c0) { b -= a - c0; a = c0; }
    if (b > c1) { a -= b - c1; b = c1; }
    return [Math.max(c0, a), Math.min(c1, b)];
  });
  const x = (i: number) => (series.length < 2 ? 50 : 3 + (i * 94) / (series.length - 1));
  const y = (v: number) => 3 + 14 * (1 - (v - domain[0]) / (domain[1] - domain[0] || 1));
  /** One polyline per unbroken run of scored points. */
  const runs = $derived.by(() => {
    const out: string[] = []; let cur: string[] = [];
    series.forEach((v, i) => { if (v === null || v === undefined) { if (cur.length > 1) out.push(cur.join(' ')); cur = []; } else cur.push(`${x(i).toFixed(2)},${y(v).toFixed(2)}`); });
    if (cur.length > 1) out.push(cur.join(' '));
    return out;
  });
  const lastIndex = $derived(series.map((v, i) => (v === null ? -1 : i)).filter((i) => i >= 0).at(-1) ?? -1);
  const label = $derived(labelProp ?? (values.length ? `Score history: ${values.length} syntheses${points.length > 60 ? ' (last 60)' : ''}, from ${Math.round(values[0])} to ${Math.round(values.at(-1)!)}, latest ${Math.round(values.at(-1)!)} of 100.` : ''));

  let state = $state<'false' | 'drawing' | 'true'>('true');
  onMount(() => {
    const keyboard = document.documentElement.dataset.input === 'keyboard';
    if (values.length < 2 || motion.reduced || keyboard || !drawnOnce(key)) { state = 'true'; return; }
    state = 'false';
    let r1 = 0, r2 = 0;
    r1 = requestAnimationFrame(() => { r2 = requestAnimationFrame(() => { state = 'drawing'; }); });
    const done = setTimeout(() => { state = 'true'; }, 330);
    return () => { cancelAnimationFrame(r1); cancelAnimationFrame(r2); clearTimeout(done); };
  });
</script>

{#if values.length >= 2}
  <svg class="spark" role="img" aria-label={label} viewBox="0 0 100 20" width={width} height="20" preserveAspectRatio="none" data-chart="sparkline" data-component="Sparkline" data-points={values.length} data-drawn={state}>
    <defs><clipPath id="trace-{uid}"><rect class="reveal" x="0" y="0" width="100" height="20" /></clipPath></defs>
    <g clip-path="url(#trace-{uid})">
      {#each runs as pts, i (i)}<polyline class="line" points={pts} />{/each}
    </g>
    {#if lastIndex >= 0}<circle class="latest" cx={x(lastIndex)} cy={y(series[lastIndex] as number)} r="2" />{/if}
  </svg>
{:else if values.length === 1}
  <span class="t-caption first" data-component="Sparkline" data-points="1">{first}</span>
{/if}

<style>
  .spark { display: inline-block; flex: none; overflow: visible; pointer-events: none; }
  .line { fill: none; stroke: var(--chart-ink, var(--fg)); stroke-width: 1.5; stroke-linejoin: round; stroke-linecap: round; vector-effect: non-scaling-stroke; }
  .latest { fill: var(--chart-5, var(--solid)); }
  .reveal { transform-box: fill-box; transform-origin: left; }
  [data-drawn="false"] .reveal { scale: 0 1; }
  [data-drawn="false"] .latest { opacity: 0; }
  [data-drawn="drawing"] .reveal { scale: 1 1; transition: scale var(--motion-enter) var(--ease-enter); }
  [data-drawn="drawing"] .latest { opacity: 1; transition: opacity var(--motion-fast) linear 200ms; }
  .first { color: var(--fg-muted); }
</style>
