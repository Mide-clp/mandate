<!-- WeekLine: the last 7 days, one point an hour (168), with the limit dashed across it; recent readings outside it
     as red dots; a tint where readings are missing after the first one (before it, the rule had no history). -->
<script lang="ts">
  import type { Line } from '$lib/types';
  import { bad } from './rule';
  let { l, width, height = 36 }: { l: Line; width: number; height?: number } = $props();
  const n = 168;
  const ser = $derived((l.series ?? []).slice(-n).concat(Array(Math.max(0, n - (l.series?.length ?? 0))).fill(null)).slice(0, n) as (number | null)[]);
  const geo = $derived.by(() => {
    const W = width, Hh = height;
    const vals = ser.filter((v): v is number => v != null).concat([l.threshold]);
    const lo = Math.min(...vals), hi = Math.max(...vals), padv = (hi - lo) * 0.15 || Math.abs(hi) * 0.1 || 1;
    const y = (v: number) => 3 + (1 - (v - (lo - padv)) / (hi - lo + 2 * padv)) * (Hh - 6);
    const x = (i: number) => (i / (n - 1)) * (W - 4) + 2;
    const first = ser.findIndex((v) => v != null);
    let d = '';
    const gaps: [number, number][] = [];
    let gs: number | null = null;
    ser.forEach((v, i) => {
      if (v == null) {
        if (first >= 0 && i > first && gs == null) gs = i;
        d += ' ';
        return;
      }
      if (gs != null) {
        gaps.push([x(gs - 1), x(i)]);
        gs = null;
      }
      d += (d.endsWith(' ') || !d ? 'M' : 'L') + x(i).toFixed(1) + ' ' + y(v).toFixed(1);
    });
    if (gs != null) gaps.push([x(gs - 1), W]);
    const dots = ser.map((v, i) => (v != null && bad(l, v) && i >= n - 12 ? [x(i), y(v)] : null)).filter((p): p is number[] => !!p);
    const lastI = ser.map((v, i) => (v == null ? -1 : i)).filter((i) => i >= 0).pop();
    const lastDot = lastI != null && !bad(l, ser[lastI] as number) ? [x(lastI), y(ser[lastI] as number)] : null;
    // a lone reading draws no line: give it a short stroke so it can be seen
    const solo = ser.filter((v) => v != null).length === 1 && lastI != null ? [x(lastI), y(ser[lastI] as number)] : null;
    return { d: d.trim(), gaps, dots, lastDot, yl: y(l.threshold), solo };
  });
  const outN = $derived(ser.filter((v) => v != null && bad(l, v)).length);
  const label = $derived(outN ? `Last 7 days: outside its limit on ${outN} hourly checks` : ser.some((v) => v != null) ? 'Last 7 days: within its limit on every check' : 'Last 7 days: no checks yet');
</script>

<svg viewBox="0 0 {width} {height}" {width} {height} role="img" aria-label={label}>
  {#each geo.gaps as g, i (i)}<rect x={g[0].toFixed(1)} y="0" width={Math.max(0, g[1] - g[0]).toFixed(1)} height={height} rx="3" class="z-gap" />{/each}
  <path d="M2 {geo.yl.toFixed(1)}H{width - 2}" class="l-k" stroke-width="1" stroke-dasharray="3 3" />
  {#if geo.d}<path d={geo.d} class="l-sp" fill="none" stroke-width="1.5" stroke-linejoin="round" />{/if}
  {#each geo.dots as p, i (i)}<circle cx={p[0].toFixed(1)} cy={p[1].toFixed(1)} r="2.2" class="i-b" />{/each}
  {#if geo.lastDot}<circle cx={geo.lastDot[0].toFixed(1)} cy={geo.lastDot[1].toFixed(1)} r="2.4" class="i-dot" />{/if}
</svg>
