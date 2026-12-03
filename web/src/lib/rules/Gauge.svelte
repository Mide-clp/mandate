<!-- Gauge: a rounded track; the allowed band in --band-ok, outside it grey (red tint when broken); the limit tick;
     the reading as a dot. The big form (FixCard) labels the limit above and the reading below. -->
<script lang="ts">
  import type { Line } from '$lib/types';
  import { ceiling, fmtv, reading, stateOf } from './rule';
  let { l, width, big = false }: { l: Line; width: number; big?: boolean } = $props();
  const Hh = $derived(big ? 14 : 8), r = $derived(big ? 7 : 5), pad = $derived(r + 1), y0 = $derived(big ? 22 : 6);
  const w = $derived(Math.max(60, width) - 2 * pad);
  const x = (v: number) => pad + ((v - l.gauge.min) / ((l.gauge.max - l.gauge.min) || 1)) * w;
  const xl = $derived(x(l.threshold));
  const broken = $derived(stateOf(l) === 'breach');
  const out = $derived(broken ? 'z-br' : 'z-st');
  const v = $derived(reading(l));
  const xr = $derived(v == null ? null : x(Math.min(l.gauge.max, Math.max(l.gauge.min, v))));
  const Ht = $derived(big ? y0 + Hh + 28 : y0 * 2 + Hh);
</script>

<svg viewBox="0 0 {width} {Ht}" {width} height={Ht} aria-hidden="true" style="max-width:100%;display:block">
  {#if ceiling(l)}
    <rect x={pad} y={y0} width={(xl - pad).toFixed(1)} height={Hh} rx={Hh / 2} class="z-okg" /><rect x={xl.toFixed(1)} y={y0} width={(pad + w - xl).toFixed(1)} height={Hh} rx={Hh / 2} class={out} />
  {:else}
    <rect x={pad} y={y0} width={(xl - pad).toFixed(1)} height={Hh} rx={Hh / 2} class={out} /><rect x={xl.toFixed(1)} y={y0} width={(pad + w - xl).toFixed(1)} height={Hh} rx={Hh / 2} class="z-okg" />
  {/if}
  <rect x={(xl - 1).toFixed(1)} y={y0 - 4} width="2" height={Hh + 8} rx="1" class="i-k" />
  {#if big}<text x={xl} y={y0 - 8} class="tb" text-anchor="middle">{l.unit === 'count' ? fmtv(l, l.threshold, false, 'limit') : `Limit ${fmtv(l, l.threshold, false, 'limit')}`}</text>{/if}
  {#if xr != null && v != null}
    <circle cx={xr.toFixed(1)} cy={y0 + Hh / 2} {r} class={broken ? 'i-b' : 'i-dot'} style="stroke:var(--field);stroke-width:2.5" />
    {#if big}<text x={xr} y={y0 + Hh + 20} class="tb" text-anchor="middle" style={broken ? 'fill:var(--stamp)' : ''}>Now {fmtv(l, v)}</text>{/if}
  {/if}
</svg>
