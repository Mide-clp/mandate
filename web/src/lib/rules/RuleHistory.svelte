<!-- RuleHistory: one rule over 24 hours, 7 days or 30 days. The allowed zone tinted green, outside grey (red tint
     while the chosen hour is outside), the reading as a green line with red dots outside the limit, the limit dashed
     with a label chip, a tint where readings are missing, and a cursor you drag (or move with [ and ]). -->
<script lang="ts">
  import type { Line } from '$lib/types';
  import { bad, ceiling, fmtv } from './rule';
  import { day } from '$lib/format';
  let { l, series, to, width, height = 200, at = $bindable(-1) }: { l: Line; series: (number | null)[]; to: string; width: number; height?: number; at?: number } = $props();
  const n = $derived(series.length || 1);
  const i = $derived(at < 0 || at >= n ? n - 1 : at);
  const W = $derived(Math.max(200, width));
  const step = $derived(W / n);
  const lo = $derived(Math.min(l.gauge.min, ...series.filter((v): v is number => v != null)));
  const hi = $derived(Math.max(l.gauge.max, ...series.filter((v): v is number => v != null)));
  const y = (v: number) => height - ((v - lo) / ((hi - lo) || 1)) * height;
  const yl = $derived(y(l.threshold));
  const hourAt = (k: number) => new Date(new Date(to).getTime() - (n - 1 - k) * 3600e3);
  const hh = (d: Date) => String(d.getUTCHours()).padStart(2, '0') + ':00';
  const geo = $derived.by(() => {
    let d = '';
    const gaps: number[] = [];
    const pts: [number, number, boolean][] = [];
    const first = series.findIndex((v) => v != null);
    series.forEach((v, k) => {
      const x = (k + 0.5) * step;
      if (v == null) {
        if (first >= 0 && k > first) gaps.push(x);
        d += ' ';
        return;
      }
      d += (d.endsWith(' ') || !d ? 'M' : 'L') + x.toFixed(1) + ' ' + y(v).toFixed(1);
      pts.push([x, y(v), bad(l, v)]);
    });
    return { d: d.trim(), gaps, pts, first };
  });
  const cur = $derived(series[i]);
  const outNow = $derived(cur != null && bad(l, cur));
  // time labels: every 6 hours on 24 h, each midnight on 7 days, every fifth midnight on 30 days
  const ticks = $derived.by(() => {
    const out: { x: number; t: string }[] = [];
    for (let k = 0; k < n; k++) {
      const d = hourAt(k), h = d.getUTCHours();
      const show = n <= 24 ? h % 6 === 0 : h === 0 && (n <= 168 || Math.floor(d.getTime() / 864e5) % 5 === 0);
      const x = k * step;
      if (show && x < W - 150) out.push({ x, t: n <= 24 ? hh(d) : day(d) });
    }
    return out;
  });
  const chip = $derived.by(() => {
    const d = hourAt(i);
    const t = (i === n - 1 ? 'Now, ' : '') + (n <= 24 ? '' : day(d) + ' ') + hh(d);
    const lw = t.length * 6.8 + 16, sx = (i + 0.5) * step;
    return { t, lw, lx: Math.max(0, Math.min(W - lw, sx - lw / 2)) };
  });
  let drag = false;
  function set(e: PointerEvent, el: Element) {
    const r = el.getBoundingClientRect();
    at = Math.max(0, Math.min(n - 1, Math.floor(((e.clientX - r.left) / r.width) * n)));
  }
</script>

<svelte:window onpointerup={() => (drag = false)} />
<div class="hist">
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="cl-b" onpointerdown={(e) => { drag = true; set(e, e.currentTarget); }} onpointermove={(e) => drag && set(e, e.currentTarget)}>
    <svg viewBox="0 0 {W} {height}" width={W} {height} role="img" aria-label="{l.name ?? 'This rule'} over the last {n <= 24 ? '24 hours' : n <= 168 ? '7 days' : '30 days'}; the limit is {fmtv(l, l.threshold)}" style="border-radius:10px">
      {#if ceiling(l)}
        <rect x="0" y="0" width={W} height={Math.max(0, yl)} class={outNow ? 'z-br' : 'z-out'} /><rect x="0" y={yl} width={W} height={Math.max(0, height - yl)} class="z-ok" />
      {:else}
        <rect x="0" y="0" width={W} height={Math.max(0, yl)} class="z-ok" /><rect x="0" y={yl} width={W} height={Math.max(0, height - yl)} class={outNow ? 'z-br' : 'z-out'} />
      {/if}
      {#each [1, 2, 3] as g (g)}<line x1="0" y1={Math.round((height * g) / 4) + 0.5} x2={W} y2={Math.round((height * g) / 4) + 0.5} class="l-r" />{/each}
      {#each geo.gaps as gx, k (k)}<rect x={gx - step / 2} y="0" width={step + 0.4} height={height} class="z-st" />{/each}
      {#if geo.d}<path d={geo.d} class="l-a" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" fill="none" />{/if}
      {#each geo.pts as p, k (k)}{#if p[2] && step >= 4}<circle cx={p[0].toFixed(1)} cy={p[1].toFixed(1)} r="3.5" class="i-b" />{/if}{/each}
      {#if geo.pts.length === 1}<circle cx={geo.pts[0][0].toFixed(1)} cy={geo.pts[0][1].toFixed(1)} r="3.5" class={geo.pts[0][2] ? 'i-b' : 'i-a'} />{/if}
      <line x1="0" y1={Math.round(yl) + 0.5} x2={W} y2={Math.round(yl) + 0.5} class="l-k" stroke-width="1.5" stroke-dasharray="4 4" />
      <rect x="4" y={(ceiling(l) ? yl - 24 : yl + 6).toFixed(1)} width="96" height="20" rx="6" class="z-fd" /><text x="10" y={ceiling(l) ? yl - 10 : yl + 20} class="tb">{l.unit === 'count' ? fmtv(l, l.threshold, false, 'limit') : `Limit ${fmtv(l, l.threshold, false, 'limit')}`}</text>
      {#if geo.first < 0}<text x={W / 2} y={height / 2} class="tb tw" text-anchor="middle">{n <= 24 ? `No checks from ${day(hourAt(0))} ${hh(hourAt(0))} to ${day(hourAt(n - 1))} ${hh(hourAt(n - 1))} UTC` : `No checks from ${day(hourAt(0))} to ${day(hourAt(n - 1))}`}</text>{/if}
      <line x1={Math.round((i + 0.5) * step) + 0.5} y1="0" x2={Math.round((i + 0.5) * step) + 0.5} y2={height} class="l-s" stroke-width="1" />
      {#if cur != null}<circle cx={((i + 0.5) * step).toFixed(1)} cy={y(cur).toFixed(1)} r="5" class={outNow ? 'i-b' : 'i-a'} style="stroke:var(--field);stroke-width:2" />{/if}
    </svg>
  </div>
  <div class="ls-time">
    <svg viewBox="0 0 {W} 44" width={W} height="44" aria-hidden="true">
      {#each ticks as t (t.x)}<text x={t.x} y="14">{t.t}</text>{/each}
      <rect x={chip.lx.toFixed(1)} y="20" width={chip.lw.toFixed(1)} height="22" rx="6" class="i-bar" /><text x={chip.lx + 8} y="35" class="tb tr">{chip.t}</text>
    </svg>
  </div>
</div>
