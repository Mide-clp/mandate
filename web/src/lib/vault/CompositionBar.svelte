<!-- CompositionBar (S05): the treasury as one bar, each token as wide as its share, in neutral greys. The limit for
     one token is a dashed rule through the bar; only the slice of a token over it is red, labelled "52.0%, limit
     40%". Each block's figures sit inside it, or under the bar when it is too narrow. Blocks slide to a new snapshot
     (transform only). A block is a button: choosing it opens the token in the panel. -->
<script lang="ts">
  import { pct, usd } from '$lib/format';
  type Part = { symbol: string; share: number | null; value_usd: number | null; stable: boolean };
  let { parts, order, width, limit, sel = null, onpick }: { parts: Part[]; order: string[]; width: number; limit: number | null; sel?: string | null; onpick: (sym: string) => void } = $props();
  const SH = 72, TOP = 26;
  const W = $derived(Math.max(200, width));
  const desk = $derived(W >= 600);
  const priced = $derived(order.map((s) => parts.find((p) => p.symbol === s)).filter((p): p is Part => !!p && p.share != null && p.share > 0));
  const sum = $derived(priced.reduce((a, p) => a + (p.share ?? 0), 0) || 1);
  const cx = $derived(limit == null ? null : Math.round(limit * W) + 0.5);
  const fill = (sym: string) => 'tk' + Math.min(4, order.indexOf(sym) + 1);
  type Geo = { p: Part; x: number; w: number; base: number; over: number; overX: number };
  const geo = $derived.by(() => {
    let cum = 0;
    const out: Geo[] = [];
    priced.forEach((p, k) => {
      const x = (cum / sum) * W;
      const w = ((p.share ?? 0) / sum) * W - (k < priced.length - 1 ? 2 : 0);
      cum += p.share ?? 0;
      const c = limit == null ? null : limit * W;
      if (c != null && !p.stable && x < c && x + w > c) out.push({ p, x, w, base: c - x - 1, over: x + w - c - 1, overX: c + 1 });
      else out.push({ p, x, w, base: w, over: 0.001, overX: x + w });
    });
    return out;
  });
  const tf = (x: number, w: number) => `transform:translate(${x.toFixed(1)}px,0px) scaleX(${Math.max(0.001, w).toFixed(2)})`;
  // labels that do not fit inside their block go under the bar, one row each when they would collide
  const below = $derived.by(() => {
    const ls: { x: number; text: string; lead: boolean }[] = [];
    for (const g of geo) {
      const t = `${g.p.symbol} ${pct(g.p.share)} · ${usd(g.p.value_usd)}`;
      if (g.w >= 96) continue;
      ls.push(g.w >= 40 ? { x: g.x, text: t, lead: false } : { x: g.x + g.w / 2, text: t, lead: true });
    }
    const used: [number, number][][] = [];
    return ls
      .sort((a, b) => (b.lead ? 1 : 0) - (a.lead ? 1 : 0) || b.x - a.x)
      .map((l) => {
        const w = l.text.length * 6.6;
        const left = Math.max(0, l.lead ? (l.x + 6 + w > W ? l.x - 6 - w : l.x + 6) : Math.min(l.x, W - w));
        const right = left + w;
        let row = 0;
        while (used[row]?.some((r) => !(right + 10 < r[0] || left > r[1] + 10))) row++;
        (used[row] ??= []).push([left, right]);
        return { ...l, left, y: TOP + SH + 22 + row * 16 };
      });
  });
  const H = $derived(TOP + SH + 46 + Math.max(0, ...below.map((l) => l.y - (TOP + SH + 38))));
  const cid = 'sc' + Math.random().toString(36).slice(2, 7);
  function key(e: KeyboardEvent, sym: string) {
    if (e.key === 'Enter' || e.key === ' ') {
      onpick(sym);
      e.preventDefault();
      e.stopPropagation();
    }
  }
</script>

<svg class="strip" viewBox="0 0 {W} {H}" width={W} height={H} role="group" aria-label="Your treasury as one bar, each token as wide as its share">
  <clipPath id={cid}><rect x="0" y={TOP} width={W} height={SH} rx="8" /></clipPath>
  <g clip-path="url(#{cid})">
    {#each geo as g (g.p.symbol)}
      {@const over = limit != null && !g.p.stable && (g.p.share ?? 0) > limit}
      <g class="blk pick" tabindex="0" role="button" aria-pressed={sel === g.p.symbol} aria-label="{g.p.symbol} {pct(g.p.share)}{g.p.stable ? ', stablecoin' : ''}, {usd(g.p.value_usd)}" onclick={() => onpick(g.p.symbol)} onkeydown={(e) => key(e, g.p.symbol)}>
        <rect class="mv {fill(g.p.symbol)}" x="0" y={TOP} width="1" height={SH} style={tf(g.x, g.base)} />
        <rect class="mv i-b" x="0" y={TOP} width="1" height={SH} style={tf(g.overX, g.over)} />
        {#if g.w >= 96}
          <text x={g.x + 8} y={TOP + 20} class="big-t on-k">{g.p.symbol}</text>
          <text x={g.x + 8} y={TOP + 37} class="val-t on-k">{pct(g.p.share)}</text>
          <text x={g.x + 8} y={TOP + 53} class="val-t on-k">{usd(g.p.value_usd)}</text>
          {#if g.p.stable}<text x={g.x + 8} y={TOP + 66} class="on-k">Stablecoin</text>{/if}
          {#if over && g.over > 56}<text x={g.x + g.w - 6} y={TOP + SH - 10} class="big-t on-s" text-anchor="end">{g.over > 116 ? `${((g.p.share ?? 0) * 100).toFixed(1)}%, limit ${Math.round((limit ?? 0) * 100)}%` : `${((g.p.share ?? 0) * 100).toFixed(0)}%`}</text>{/if}
        {:else if g.w >= 40}
          <text x={g.x + 8} y={TOP + 20} class="big-t on-k">{g.p.symbol}</text>
        {/if}
        <rect class="sel-ring" x={(g.x + 1).toFixed(1)} y={TOP + 1} width={Math.max(1, g.w - 2).toFixed(1)} height={SH - 2} rx="7" fill="none" stroke={sel === g.p.symbol ? 'var(--ink)' : undefined} stroke-width={sel === g.p.symbol ? 2 : undefined} />
      </g>
    {/each}
  </g>
  {#if cx != null}
    <text x={cx} y="14" class="tk" text-anchor="middle" style="font-weight:600">{desk ? `Your limit, ${Math.round((limit ?? 0) * 100)}%` : `Limit ${Math.round((limit ?? 0) * 100)}%`}</text>
    <line x1={cx} y1="19" x2={cx} y2={TOP + SH + 4} class="l-k" stroke-width="1.5" stroke-dasharray="3 3" />
  {/if}
  {#each geo as g (g.p.symbol)}{#if sel === g.p.symbol}<rect class="i-k" x={g.x + 4} y={TOP + SH + 6} width={Math.max(1, g.w - 8)} height="3" />{/if}{/each}
  {#each below as l (l.text)}
    {#if l.lead}<line x1={Math.round(Math.min(l.x, W - 1)) + 0.5} y1={TOP + SH + 2} x2={Math.round(Math.min(l.x, W - 1)) + 0.5} y2={l.y + 2} class="l-e" stroke-width="1" />{/if}
    <text x={l.left} y={l.y} class="tk">{l.text}</text>
  {/each}
</svg>
