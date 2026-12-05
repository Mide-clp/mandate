<!-- A fact's daily numbers since Mandate began, as one small line with its latest point. -->
<script lang="ts">
  import { dd, type TrendPoint } from '$lib/desk';
  let { t, w = 72, h = 18 }: { t: TrendPoint[]; w?: number; h?: number } = $props();
  const pts = $derived.by(() => {
    if (t.length < 2) return [] as [number, number][];
    const v = t.map((x) => x.value), mn = Math.min(...v), mx = Math.max(...v), r = mx - mn || 1;
    return v.map((y, i) => [2 + (i * (w - 4)) / (v.length - 1), h - 3 - ((y - mn) / r) * (h - 6)] as [number, number]);
  });
  const last = $derived(pts[pts.length - 1]);
</script>

{#if pts.length > 1}
  <svg class="spark" width={w} height={h} viewBox="0 0 {w} {h}" role="img" aria-label="{t.length} daily numbers since {dd(t[0].at)}">
    <polyline points={pts.map((p) => p.map((x) => x.toFixed(1)).join(',')).join(' ')} fill="none" stroke="var(--accent)" stroke-width="1.5" stroke-linejoin="round" stroke-linecap="round" />
    <circle cx={last[0]} cy={last[1]} r="2.5" fill="var(--accent)" />
  </svg>
{/if}
