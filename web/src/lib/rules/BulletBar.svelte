<!-- BulletBar: a track, the allowed zone in --band-ok, the reading as a bar from the scale's start (red when
     outside), a limit tick, and the scale labelled at its start, the limit and its end. -->
<script lang="ts">
  import type { Line } from '$lib/types';
  import { ceiling, fmtEnd, fmtv, reading, stateOf } from './rule';
  let { l, width }: { l: Line; width: number } = $props();
  const pad = 2;
  const w = $derived(Math.max(40, width) - 2 * pad);
  const x = (v: number) => pad + ((Math.max(l.gauge.min, Math.min(l.gauge.max, v)) - l.gauge.min) / ((l.gauge.max - l.gauge.min) || 1)) * w;
  const xl = $derived(x(l.threshold));
  const v = $derived(reading(l));
  const out = $derived(stateOf(l) === 'breach' || stateOf(l) === 'tripping');
</script>

<svg class="bul" viewBox="0 0 {width} 34" {width} height="34" role="img" aria-label="{v == null ? 'Could not check' : fmtv(l, v)}; {l.unit === 'count' ? fmtv(l, l.threshold, false, 'limit') : `the limit is ${fmtv(l, l.threshold, false, 'limit')}`}">
  <rect x={pad} y="4" width={w} height="12" rx="3" class="z-st" />
  {#if ceiling(l)}<rect x={pad} y="4" width={(xl - pad).toFixed(1)} height="12" rx="3" class="z-okz" />{:else}<rect x={xl.toFixed(1)} y="4" width={(pad + w - xl).toFixed(1)} height="12" rx="3" class="z-okz" />{/if}
  {#if v != null}<rect x={pad} y="7.5" width={Math.max(2, x(v) - pad).toFixed(1)} height="5" rx="2.5" class={out ? 'i-b' : 'i-dot'} />{/if}
  <rect x={(xl - 1).toFixed(1)} y="1" width="2" height="18" rx="1" class="i-k" />
  {#if l.unit !== 'count'}
    <text x={pad} y="31" class="tsc" text-anchor="start">{fmtv(l, l.gauge.min, false, 'scale')}</text>
    {#if xl - pad > 26 && pad + w - xl > 40}<text x={xl} y="31" class="tsc" text-anchor="middle">{fmtv(l, l.threshold, false, 'scale')}</text>{/if}
    <text x={pad + w} y="31" class="tsc" text-anchor="end">{fmtEnd(l, l.gauge.max)}</text>
  {/if}
</svg>
