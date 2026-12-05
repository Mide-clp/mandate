<!--
  EquityCurve: the portfolio's value over time from its position log (console-charts line form, operator decision:
  money includes what the trading earned or lost). One ink line for value, a dashed muted line for what was put in,
  the latest point in the accent, the first and last day under the plot and the low and high at the left. Daily
  closes (the last log point of each UTC day). The value line traces in once per mount; refetches swap instantly;
  reduced motion draws it fully formed.
  Props: points (PortfolioPoint[] oldest first), height (px).
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import type { PortfolioPoint } from '#lib/api';
  import { motion } from '#lib/motion.svelte';
  import { dollars } from './fmt';
  import { short } from './days';

  let { points, height = 120 }: { points: PortfolioPoint[]; height?: number } = $props();
  let w = $state(320);
  const daily = $derived.by(() => {
    // eslint-disable-next-line svelte/prefer-svelte-reactivity -- local to this derivation
    const m = new Map<string, PortfolioPoint>();
    for (const p of points) if (p.value > 0) m.set(p.date.slice(0, 10), p);
    return [...m.entries()].map(([day, p]) => ({ day, value: p.value, invested: p.invested }));
  });
  const lo = $derived(Math.min(...daily.map((d) => Math.min(d.value, d.invested))));
  const hi = $derived(Math.max(...daily.map((d) => Math.max(d.value, d.invested))));
  const pad = 6;
  const x = (i: number) => (daily.length < 2 ? w / 2 : pad + (i / (daily.length - 1)) * (w - pad * 2));
  const y = (v: number) => (hi === lo ? height / 2 : pad + (1 - (v - lo) / (hi - lo)) * (height - pad * 2));
  const path = (k: 'value' | 'invested') => daily.map((d, i) => `${i ? 'L' : 'M'}${r1(x(i))} ${r1(y(d[k]))}`).join(' ');
  const r1 = (v: number) => Math.round(v * 10) / 10;
  const last = $derived(daily[daily.length - 1]);
  const first = $derived(daily[0]);

  let line = $state<SVGPathElement | null>(null);
  onMount(() => {
    if (!line || motion.reduced) return;
    const len = line.getTotalLength();
    const a = line.animate([{ strokeDasharray: `${len} ${len}`, strokeDashoffset: len }, { strokeDasharray: `${len} ${len}`, strokeDashoffset: 0 }], { duration: 700, delay: 150, easing: 'cubic-bezier(.22, 1, .36, 1)', fill: 'backwards' });
    const stop = () => { try { a.finish(); } catch { /* done */ } };
    window.addEventListener('pointerdown', stop, { capture: true, once: true });
    a.finished.then(() => a.cancel()).catch(() => undefined);
    return stop;
  });
</script>

{#if daily.length >= 2}
  <figure class="eq" data-component="EquityCurve" bind:clientWidth={w}>
    <svg width={w} {height} viewBox={`0 0 ${w} ${height}`} role="img"
      aria-label={`Portfolio value from ${short(first.day)} to ${short(last.day)}: ${dollars(first.value)} to ${dollars(last.value)}, against ${dollars(last.invested)} put in.`}>
      <line class="grid" x1="0" x2={w} y1={height - 0.5} y2={height - 0.5} />
      <path class="inv" d={path('invested')} />
      <path class="val" bind:this={line} d={path('value')} />
      <circle class="dot" cx={x(daily.length - 1)} cy={y(last.value)} r="2.5" />
    </svg>
    <figcaption class="t-caption cap">
      <span>{short(first.day)}</span>
      <span class="key"><i class="k-val"></i>Value <i class="k-inv"></i>Put in</span>
      <span>{short(last.day)}</span>
    </figcaption>
  </figure>
{/if}

<style>
  .eq { margin: 0; display: grid; gap: var(--size-1); min-width: 0; }
  svg { display: block; overflow: visible; }
  .grid { stroke: var(--border-subtle); stroke-width: 1; }
  .val { fill: none; stroke: var(--fg); stroke-width: 1.5; stroke-linejoin: round; stroke-linecap: round; }
  .inv { fill: none; stroke: var(--fg-muted); stroke-width: 1; stroke-dasharray: 3 3; }
  .dot { fill: var(--chart-5); }
  .cap { display: flex; justify-content: space-between; color: var(--fg-muted); }
  .key { display: inline-flex; align-items: center; gap: 6px; }
  .key i { display: inline-block; width: 12px; height: 0; border-top: 1.5px solid var(--fg); }
  .key i.k-inv { border-top: 1px dashed var(--fg-muted); margin-left: var(--size-2); }
</style>
