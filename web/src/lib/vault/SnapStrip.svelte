<!-- "The same bar, every few hours since yesterday": one small bar per stored snapshot on a time rule. Choosing one
     shows the treasury as it stood then; the chosen time sits in a green chip ("Now, 14:00" for the latest). -->
<script lang="ts">
  import type { Snapshot } from '$lib/types';
  import { day, hhmm } from '$lib/format';
  let { snaps, order, width, limit, at, onpick }: { snaps: Snapshot[]; order: string[]; width: number; limit: number | null; at: number; onpick: (i: number) => void } = $props();
  const W = $derived(Math.max(200, width));
  const desk = $derived(W >= 600);
  const n = $derived(snaps.length);
  const cw = $derived(W / Math.max(1, n));
  const mh = 12, RY = 22;
  const fill = (sym: string) => 'tk' + Math.min(4, Math.max(0, order.indexOf(sym)) + 1);
  const cid = 'sn' + Math.random().toString(36).slice(2, 7);
  // a label names the day when it is not the latest snapshot's day
  const lastDay = $derived(snaps.length ? snaps[snaps.length - 1].at.slice(0, 10) : '');
  const label = (s: Snapshot) => (s.at.slice(0, 10) !== lastDay && desk ? `${day(s.at)} ${hhmm(s.at)}` : hhmm(s.at));
  function cells(s: Snapshot, i: number) {
    const ps = order.map((sym) => s.holdings.find((h) => h.symbol === sym)).filter((h) => h && h.share != null && h.share > 0) as Snapshot['holdings'];
    const sum = ps.reduce((a, h) => a + (h.share ?? 0), 0) || 1;
    const x0 = i * cw + 6, w = cw - 12;
    let c = 0;
    const out: { x: number; w: number; cls: string }[] = [];
    for (const h of ps) {
      const x = x0 + (c / sum) * w, ww = ((h.share ?? 0) / sum) * w;
      c += h.share ?? 0;
      const lx = limit == null ? null : x0 + limit * w;
      if (lx != null && !h.stable && (h.share ?? 0) > (limit ?? 1)) {
        out.push({ x, w: lx - x, cls: fill(h.symbol) }, { x: lx, w: x + ww - lx - 1, cls: 'i-b' });
      } else out.push({ x, w: Math.max(0.5, ww - 1), cls: fill(h.symbol) });
    }
    return { x0, w, out, unread: s.status !== 'ok' || !ps.length };
  }
  function key(e: KeyboardEvent, i: number) {
    if (e.key === 'Enter' || e.key === ' ') {
      onpick(i);
      e.preventDefault();
      e.stopPropagation();
    }
  }
</script>

<svg class="snaps" viewBox="0 0 {W} 52" width={W} height="52" role="group" aria-label="The treasury at each stored reading">
  <line x1="0" y1={RY + 0.5} x2={W} y2={RY + 0.5} class="l-r" stroke-width="1" />
  {#each snaps as s, i (s.id)}
    {@const g = cells(s, i)}
    {@const mid = i * cw + cw / 2}
    {@const t2 = i === n - 1 && desk ? 'Now, ' + label(s) : label(s)}
    <g class="sn pick" tabindex="0" role="button" aria-pressed={i === at} aria-label="The treasury at {day(s.at)} {hhmm(s.at)}" onclick={() => onpick(i)} onkeydown={(e) => key(e, i)}>
      <rect class="hit" x={(i * cw + 2).toFixed(1)} y="-4" width={(cw - 4).toFixed(1)} height="56" />
      {#if g.unread}
        <rect x={g.x0} y="2" width={g.w} height={mh} class="z-wn" rx="4" /><text x={g.x0 + 6} y="12" class="tw">{desk ? 'Could not read' : 'No read'}</text>
      {:else}
        <clipPath id="{cid}{i}"><rect x={g.x0.toFixed(1)} y="2" width={g.w.toFixed(1)} height={mh} rx="4" /></clipPath>
        <g clip-path="url(#{cid}{i})">{#each g.out as r, k (k)}<rect x={r.x.toFixed(1)} y="2" width={Math.max(0, r.w).toFixed(1)} height={mh} class={r.cls} />{/each}</g>
        {#if limit != null}<line x1={Math.round(g.x0 + limit * g.w) + 0.5} y1="0" x2={Math.round(g.x0 + limit * g.w) + 0.5} y2={mh + 4} class="l-k" stroke-width="1" stroke-dasharray="2 2" />{/if}
      {/if}
      {#if i === at}
        {@const lw = t2.length * 6.8 + 16}
        {@const lx = Math.max(0, Math.min(W - lw, mid - lw / 2))}
        <rect x={lx} y={RY + 8} width={lw} height="20" class="z-ok" rx="10" /><text x={lx + lw / 2} y={RY + 22} class="ta" text-anchor="middle" style="font-weight:600">{t2}</text>
      {:else}
        <text x={mid} y={RY + 22} text-anchor="middle">{label(s)}</text>
      {/if}
    </g>
  {/each}
</svg>
