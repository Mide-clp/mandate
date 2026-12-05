<!-- One condition's number when the note was written and at each daily check, against its dashed limit. The dots take
     the state colours; a grey band stands where a check found no number. -->
<script lang="ts">
  import { dd, type Condition } from '$lib/desk';
  let { c, written, limit }: { c: Condition; written: string | null; limit: number | null } = $props();
  const W = 332, H = 132, L = 8, R = 8, T = 14, B = 22;
  const pts = $derived([{ at: written, v: c.value_at_freeze, s: 'w' }, ...c.checks.map((k) => ({ at: k.at, v: k.value, s: k.state as string }))]);
  const vals = $derived([...pts.filter((p) => p.v != null).map((p) => p.v as number), ...(limit != null ? [limit] : [])]);
  const mn = $derived(Math.min(...vals)), mx = $derived(Math.max(...vals));
  const pad = $derived((mx - mn) * 0.18 || Math.abs(mx) * 0.1 || 1);
  const y = (val: number) => T + (1 - (val - (mn - pad)) / (mx - mn + 2 * pad)) * (H - T - B);
  const x = (i: number) => L + (pts.length === 1 ? 0 : (i * (W - L - R)) / (pts.length - 1));
  const col: Record<string, string> = { holds: 'var(--accent)', w: 'var(--ink-faint)', out: 'var(--warn)', broken: 'var(--stamp)', unknown: 'var(--ink-faint)' };
  const path = $derived.by(() => {
    let s = '', pen = false;
    pts.forEach((p, i) => { if (p.v == null) { pen = false; return; } s += `${pen ? 'L' : 'M'}${x(i).toFixed(1)} ${y(p.v).toFixed(1)}`; pen = true; });
    return s;
  });
</script>

{#if vals.length}
  <svg width="100%" viewBox="0 0 {W} {H}" role="img" aria-label="{c.text}: {pts.length} numbers against the limit">
    {#if limit != null}
      <line x1={L} x2={W - R} y1={y(limit)} y2={y(limit)} stroke="var(--ink)" stroke-width="1" stroke-dasharray="4 3" />
      <text x={W - R} y={y(limit) - 5} text-anchor="end" font-size="11" fill="var(--ink-soft)">Limit</text>
    {/if}
    <path d={path} fill="none" stroke="var(--accent)" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
    {#each pts as p, i (i)}
      {#if p.v == null}<rect x={x(i) - 5} y={T} width="10" height={H - T - B} fill="var(--stock-deep)" rx="3" />
      {:else}<circle cx={x(i)} cy={y(p.v)} r="3.5" fill={col[p.s] ?? col.holds} stroke="var(--stock)" stroke-width="1.5" />{/if}
      {#if i === 0 || i === pts.length - 1}<text x={x(i)} y={H - 6} text-anchor={i === 0 ? 'start' : 'end'} font-size="11" fill="var(--ink-faint)">{dd(p.at)}</text>{/if}
    {/each}
  </svg>
{/if}
