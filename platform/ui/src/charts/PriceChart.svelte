<!--
  PriceChart: the asset page's price (or money locked) line for one range (console-charts, the line form; plain SVG
  like Sparkline, so every mark is a DOM node and nothing waits for a chart library). Ink line on paper, no area fill,
  three hairline gridlines with their values in mono at the right edge, a dashed hairline at the range's opening value
  (so above and below read at a glance), the newest point as the one accent dot. x labels: the first, middle and last
  times. Reading it: hover or drag across the plot, or focus it and use Left and Right (Home and End jump); a hairline
  and a dot follow, and the readout above names the time, the value and the move since the range opened, in words as
  well as colour. `cursor` is bindable so the page's big figure can follow it.
  Motion: the line draws in from the left (a clip wipe, 640 ms, ease.studio) on mount and on each range change, keyed
  on drawKey; refetches with the same key swap in place. Reduced motion draws it formed.
  An optional second series (a protocol's daily fees) renders as a 40 px strip of thin ink bars under the line, sharing
  the x axis and the cursor.
  Rules and markers (the asset page redesign, 18 Oct 2026): `rules` draws labelled horizontal lines (your entry price,
  the thesis's price floor) and widens the scale to hold them; `marks` pins lettered story markers on the line at
  their time (B bought, S sold, L locked, x a condition failed, R research finished). The pins pop in one after another
  once the line has drawn; hovering a pin sets `hot` (bindable) to its key, and a pin whose key is `hot` (from the
  page's timeline) is lit. Reduced motion: the pins are simply there.
  Props: points ({ t, v } oldest first), label (accessible name), fmt (value words), tick (axis time), readout (cursor
  time), height (px), drawKey, cursor (bindable index or null), second ({ points, label, fmt } or null), note (a
  caption under the axis), rules ({ v, label, tone? }[]), marks ({ key, t, letter, label, tone? }[]), hot (bindable).
  Shared by platform/ui (decision D23) unchanged but for the empty sentence, which is a prop (emptyWord), and the value axis width is a prop (axisWidth, px, default 72) for long unit words such as a memecoin's
  price in SOL; a label wider than it is cut with an ellipsis rather than pushing the page sideways.
  Hooks: [data-component="PriceChart"], [data-plot], [data-points], [data-drawn], [data-readout], [data-second],
  [data-rule={label}], [data-mark={key}].
-->
<script lang="ts">
  type P = { t: number; v: number };
  type Rule = { v: number; label: string; tone?: 'danger' | 'muted' };
  type Mark = { key: string; t: number; letter: string; label: string; tone?: 'danger' | 'ok' | 'ink' };
  let { points, label, fmt, tick, readout, height = 200, drawKey = '', cursor = $bindable(null), second = null, note = '', rules = [], marks = [], hot = $bindable(null), emptyWord = 'Not enough points in this range to draw a line.', axisWidth = 72 }: {
    points: P[]; label: string; fmt: (v: number) => string; tick: (t: number) => string; readout: (t: number) => string;
    height?: number; drawKey?: string; cursor?: number | null; second?: { points: P[]; label: string; fmt: (v: number) => string } | null; note?: string;
    rules?: Rule[]; marks?: Mark[]; hot?: string | null; emptyWord?: string; axisWidth?: number;
  } = $props();

  const W = 1000;
  const n = $derived(points.length);
  const geo = $derived.by(() => {
    if (n < 2) return null;
    const pv = points.map((p) => p.v);
    const plo = Math.min(...pv), phi = Math.max(...pv);
    // a rule widens the scale only when it is near the line (within the line's own span again), so a far floor
    // never flattens the price into a hairline; a rule out of reach is said in the caption instead
    const near = (v: number) => v >= plo - (phi - plo || phi * 0.2) * 1.5 && v <= phi + (phi - plo || phi * 0.2) * 1.5;
    const vs = [...pv, ...rules.map((r) => r.v).filter(near)];
    let lo = Math.min(...vs), hi = Math.max(...vs);
    if (hi === lo) { hi = hi * 1.01 || 1; lo = lo * 0.99; }
    const pad = (hi - lo) * 0.1;
    const top = hi + pad, bot = lo - pad;
    const t0 = points[0].t, t1 = points[n - 1].t;
    const x = (t: number) => ((t - t0) / (t1 - t0 || 1)) * W;
    const y = (v: number) => ((top - v) / (top - bot)) * height;
    const d = points.map((p, i) => `${i ? 'L' : 'M'}${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`).join(' ');
    const grid = [hi, (hi + lo) / 2, lo].map((v) => ({ v, y: y(v) }));
    const ruleAt = rules.filter((r) => near(r.v)).map((r) => ({ ...r, y: y(r.v) }));
    const pins = marks.filter((m) => m.t >= t0 - 1 && m.t <= t1 + 1).map((m) => {
      let k = 0;
      for (let i = 1; i < n; i++) if (Math.abs(points[i].t - m.t) < Math.abs(points[k].t - m.t)) k = i;
      return { ...m, left: (x(points[k].t) / W) * 100, top: (y(points[k].v) / height) * 100 };
    });
    return { d, grid, x, y, base: y(points[0].v), ruleAt, pins, far: rules.filter((r) => !near(r.v)) };
  });
  const at = $derived(cursor !== null && cursor >= 0 && cursor < n ? cursor : n - 1);
  const pt = $derived(points[at] ?? null);
  const moved = $derived(pt && points[0]?.v ? (pt.v / points[0].v - 1) * 100 : null);
  const dir = $derived(moved === null || Math.abs(moved) < 0.05 ? 'flat' : moved > 0 ? 'up' : 'down');
  const movedText = $derived(moved === null ? '' : `${moved > 0.05 ? '+' : moved < -0.05 ? '-' : ''}${Math.abs(moved) >= 1000 ? Math.round(Math.abs(moved)).toLocaleString('en-US') : Math.abs(moved).toFixed(1)}%`);
  // The middle label sits at the middle of the time axis (a line can be denser at its end, as a stock's last session).
  const ticks = $derived(n >= 2 ? [points[0].t, (points[0].t + points[n - 1].t) / 2, points[n - 1].t] : []);

  // The fees strip: one bar per point, on the same time axis.
  const bars = $derived.by(() => {
    if (!second || second.points.length < 2 || n < 2 || !geo) return null;
    const max = Math.max(...second.points.map((p) => p.v)) || 1;
    const w = Math.max(1, (W / second.points.length) * 0.5);
    const t0 = points[0].t, t1 = points[n - 1].t;
    return second.points.filter((p) => p.t >= t0 && p.t <= t1).map((p) => ({ t: p.t, v: p.v, x: ((p.t - t0) / (t1 - t0 || 1)) * W - w / 2, w, h: Math.max(1, (p.v / max) * 36) }));
  });
  const secondAt = $derived.by(() => {
    if (!bars?.length || !pt) return null;
    let best = bars[0];
    for (const b of bars) if (Math.abs(b.t - pt.t) < Math.abs(best.t - pt.t)) best = b;
    return best;
  });

  function move(e: PointerEvent) {
    const area = (e.currentTarget as HTMLElement).querySelector('.area');
    if (!area || n < 2) return;
    const r = area.getBoundingClientRect();
    const f = Math.max(0, Math.min(1, (e.clientX - r.left) / r.width));
    const t = points[0].t + f * (points[n - 1].t - points[0].t);
    let i = 0;
    for (let k = 1; k < n; k++) if (Math.abs(points[k].t - t) < Math.abs(points[i].t - t)) i = k;
    cursor = i;
  }
  function key(e: KeyboardEvent) {
    const step = e.shiftKey ? 10 : 1;
    const go: Record<string, () => number | null> = {
      ArrowLeft: () => Math.max(0, at - step), ArrowRight: () => Math.min(n - 1, at + step), Home: () => 0, End: () => null,
    };
    if (!(e.key in go)) return;
    e.preventDefault();
    cursor = go[e.key]();
  }
  const left = (t: number) => (geo ? (geo.x(t) / W) * 100 : 0);
  const top = (v: number) => (geo ? (geo.y(v) / height) * 100 : 0);
</script>

<figure class="pc" data-component="PriceChart" data-points={n} style:--axis={`${axisWidth}px`}>
  {#if geo && pt}
    <p class="readout" data-readout aria-hidden="true">
      <span class="t-caption when">{readout(pt.t)}{cursor === null ? ' · latest' : ''}</span>
      <span class="t-data val">{fmt(pt.v)}</span>
      {#if movedText}<span class="t-data mv" data-dir={dir}>{dir === 'up' ? '▲' : dir === 'down' ? '▼' : ''} {movedText}</span>{/if}
    </p>
    <div class="plot" style:height={`${height}px`} data-plot role="slider" tabindex="0"
      aria-label={`${label}. Left and Right move along the line, Home and End jump to the ends.`}
      aria-valuemin={0} aria-valuemax={n - 1} aria-valuenow={at}
      aria-valuetext={`${readout(pt.t)}: ${fmt(pt.v)}${movedText ? `, ${dir === 'flat' ? 'flat' : `${dir} ${movedText.replace(/^[+-]/, '')}`} since the range opened` : ''}`}
      onpointermove={move} onpointerdown={move} onpointerleave={(e) => { if (e.pointerType === 'mouse') cursor = null; }} onkeydown={key}>
      <div class="area">
        <svg viewBox={`0 0 ${W} ${height}`} preserveAspectRatio="none" aria-hidden="true" focusable="false">
          {#each geo.grid as g, i (i)}<line class="grid" x1="0" x2={W} y1={g.y} y2={g.y} />{/each}
          <line class="base" x1="0" x2={W} y1={geo.base} y2={geo.base} />
          {#each geo.ruleAt as r (r.label)}<line class="rule" data-tone={r.tone} x1="0" x2={W} y1={r.y} y2={r.y} />{/each}
          {#key drawKey}<g class="draw"><path class="ink" d={geo.d} /></g>{/key}
        </svg>
        {#each geo.ruleAt as r (r.label)}<span class="rlab t-micro" data-rule={r.label} data-tone={r.tone} style:top={`${(r.y / height) * 100}%`} aria-hidden="true">{r.label} {fmt(r.v)}</span>{/each}
        {#key drawKey}
          {#each geo.pins as m, i (m.key)}
            <span class="pin t-micro" class:lit={hot === m.key} data-mark={m.key} data-tone={m.tone} style:left={`${m.left}%`} style:top={`${m.top}%`} style:--i={i}
              title={m.label} aria-hidden="true" onpointerenter={() => (hot = m.key)} onpointerleave={() => (hot = null)}>{m.letter}</span>
          {/each}
        {/key}
        {#if cursor !== null}<i class="hair" style:left={`${left(pt.t)}%`} aria-hidden="true"></i>{/if}
        <i class="dot" class:latest={cursor === null} style:left={`${left(pt.t)}%`} style:top={`${top(pt.v)}%`} aria-hidden="true"></i>
      </div>
      {#each geo.grid as g, i (i)}<span class="ylab t-micro" style:top={`${(g.y / height) * 100}%`} aria-hidden="true">{fmt(g.v)}</span>{/each}
    </div>
    <p class="axis t-micro" aria-hidden="true">{#each ticks as tk, i (i)}<span>{tick(tk)}</span>{/each}</p>
    {#if bars && second}
      <div class="second" data-second aria-label={`${second.label}${secondAt ? `: ${second.fmt(secondAt.v)} on ${readout(secondAt.t)}` : ''}`} role="img">
        <p class="t-caption slab"><span>{second.label}</span>{#if secondAt}<span class="t-data">{second.fmt(secondAt.v)}</span>{/if}</p>
        <svg viewBox={`0 0 ${W} 36`} preserveAspectRatio="none" aria-hidden="true" focusable="false">
          {#each bars as b (b.t)}<rect x={b.x} y={36 - b.h} width={b.w} height={b.h} class:on={secondAt?.t === b.t} data-v={b.v} />{/each}
        </svg>
      </div>
    {/if}
  {:else}
    <div class="empty" style:height={`${height}px`}><p class="t-secondary">{emptyWord}</p></div>
  {/if}
  {#if geo?.pins.length}<ul class="sr-only">{#each geo.pins as m (m.key)}<li>{m.label}</li>{/each}</ul>{/if}
  {#if note || geo?.far.length}<figcaption class="t-caption note">{note}{#if geo?.far.length}{note ? ' ' : ''}{geo.far.map((r) => `${r.label} ${fmt(r.v)} sits off the chart.`).join(' ')}{/if}</figcaption>{/if}
</figure>

<style>
  .pc { margin: 0; display: grid; gap: var(--size-2); min-width: 0; }
  .readout { display: flex; align-items: baseline; gap: var(--size-3); min-height: var(--text-secondary-lh); margin: 0; }
  .when { color: var(--fg-muted); margin-right: auto; }
  .mv[data-dir="up"] { color: var(--fg-success); }
  .mv[data-dir="down"] { color: var(--fg-danger); }
  .mv[data-dir="flat"] { color: var(--fg-muted); }
  .area { position: absolute; inset: 0 var(--axis, 72px) 0 0; }
  .plot { position: relative; cursor: crosshair; touch-action: pan-y; outline: none; border-radius: var(--radius-md); }
  .plot:focus-visible { outline: 2px solid var(--ring); outline-offset: 6px; box-shadow: 0 0 0 10px var(--ring-contrast); }
  svg { display: block; width: 100%; height: 100%; overflow: visible; }
  .grid { stroke: var(--chart-grid, var(--border-subtle)); stroke-width: 1; vector-effect: non-scaling-stroke; }
  .base { stroke: var(--chart-label, var(--fg-muted)); stroke-width: 1; stroke-dasharray: 2 4; vector-effect: non-scaling-stroke; opacity: 0.7; }
  .ink { fill: none; stroke: var(--chart-ink, var(--fg)); stroke-width: 1.75; stroke-linejoin: round; stroke-linecap: round; vector-effect: non-scaling-stroke; }
  .ylab { font-family: var(--font-figure); position: absolute; right: 0; width: calc(var(--axis, 72px) - 8px); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; translate: 0 -50%; text-align: left; color: var(--chart-label, var(--fg-muted)); pointer-events: none; }
  .hair { position: absolute; top: 0; bottom: 0; width: 1px; margin-left: -0.5px; background: var(--fg); opacity: 0.35; pointer-events: none; }
  .dot { position: absolute; width: 8px; height: 8px; margin: -4px 0 0 -4px; border-radius: var(--radius-pill); background: var(--fg); box-shadow: 0 0 0 3px var(--bg-app); pointer-events: none; }
  .dot.latest { background: var(--chart-5, var(--solid)); }
  .axis { display: flex; justify-content: space-between; margin: 0 var(--axis, 72px) 0 0; color: var(--chart-label, var(--fg-muted)); }
  .second svg { width: calc(100% - var(--axis, 72px)); }
  .second { display: grid; gap: var(--size-1); padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .slab { display: flex; justify-content: space-between; margin: 0; color: var(--fg-muted); }
  .second svg { height: 36px; }
  .second rect { fill: var(--chart-ink, var(--fg)); opacity: 0.35; }
  .second rect.on { fill: var(--chart-5, var(--solid)); opacity: 1; }
  .empty { display: grid; place-items: center; border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); color: var(--fg-muted); }
  .note { margin: 0; color: var(--fg-muted); }
  .rule { stroke: var(--fg); stroke-width: 1; stroke-dasharray: 6 4; vector-effect: non-scaling-stroke; opacity: 0.6; }
  .rule[data-tone="danger"] { stroke: var(--fg-danger); opacity: 0.9; }
  .rlab { position: absolute; left: 4px; translate: 0 -120%; padding: 0 4px; background: var(--bg-app); color: var(--fg); white-space: nowrap; pointer-events: none; }
  .rlab[data-tone="danger"] { color: var(--fg-danger); }
  .pin { position: absolute; display: grid; place-items: center; width: 18px; height: 18px; margin: -26px 0 0 -9px; border-radius: var(--radius-pill); background: var(--fg); color: var(--bg-app); font-weight: 500; cursor: default; z-index: 1; }
  .pin::after { content: ""; position: absolute; left: 50%; top: 100%; width: 1px; height: 8px; background: var(--fg); }
  .pin[data-tone="danger"] { background: var(--fg-danger); }
  .pin[data-tone="danger"]::after { background: var(--fg-danger); }
  .pin[data-tone="ok"] { background: var(--fg-success); }
  .pin[data-tone="ok"]::after { background: var(--fg-success); }
  .pin.lit { box-shadow: 0 0 0 3px var(--bg-app), 0 0 0 5px var(--fg); scale: 1.15; }
  @media (prefers-reduced-motion: no-preference) {
    .pin { animation: asset-pin 360ms var(--ease-spring) backwards; animation-delay: calc(640ms + var(--i) * 90ms); transition: scale var(--motion-base) var(--ease-in-place); }
  }
  @keyframes -global-asset-pin { from { scale: 0; opacity: 0; } to { scale: 1; opacity: 1; } }
  @media (prefers-reduced-motion: no-preference) {
    .draw { animation: asset-draw 640ms var(--ease-studio) both; }
  }
  @keyframes -global-asset-draw { from { clip-path: inset(-8px 100% -8px 0); } to { clip-path: inset(-8px -8px -8px 0); } }
</style>
