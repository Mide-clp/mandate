<!--
  ValueHeldChart: what your holding was worth day by day (the operator, 18 Oct 2026: "for assets I hold, when I open
  the detailed page, can you build the chart for the value I hold over time, not just asset price"). The ink line is
  the value held (quantity times the day's price, summed over every book); the dashed line is what you put in (the
  cost of what you still hold); B and S pins mark the days the quantity changed. A cursor (hover, drag, or Left and
  Right with the plot focused) reads one day: quantity, price (said as carried forward when the day had no price of
  its own), value, put in and P&L, with each book's share when more than one book holds it.
  Motion: the value line draws in from the left (asset-draw, 640 ms) on mount and on each window change, and the pins
  pop in after it; reduced motion draws it formed.
  Props: days (PositionDay[], oldest first), trades (PositionTrade[]), books (portfolio id to name), height, hot
  (bindable marker key, shared with the timeline).
  Hooks: [data-component="ValueHeldChart"], [data-window={key}], [data-vh-readout], [data-mark={key}], [data-invested].
Shared by platform/ui (decision D23): plain days and trades, with fmt (money), qty and day words as props, and the line words (valueWord, investedWord);
  Meme Desk passes SOL and its fills. books is optional.
-->
<script lang="ts">
  import { dollars, day as dayWord } from './words';
  type PositionDay = { day: string; qty: number; price: number | null; value: number; invested: number; pnl: number; priced_on?: string | null; books?: { portfolio_id: string; qty: number; value: number }[] };
  type PositionTrade = { at: string; day: string; side: 'buy' | 'sell'; qty_delta: number; price: number | null; book?: string };

  let { days, trades = [], books = {}, height = 232, hot = $bindable(null), fmt = (n: number) => dollars(n), qty = (n: number) => (Math.abs(n) >= 100 ? Math.round(n).toLocaleString('en-US') : String(Number(n.toFixed(4)))), dayText: dayFmt = (d: string) => dayWord(d),
    valueWord = 'Value held', investedWord = 'Put in', qtyWord = 'Quantity', priceWord = 'Price', boughtWord = 'Bought', soldWord = 'Sold', axisWidth = 72 }: {
    days: PositionDay[]; trades?: PositionTrade[]; books?: Record<string, string>; height?: number; hot?: string | null;
    fmt?: (n: number) => string; qty?: (n: number) => string; dayText?: (d: string) => string; valueWord?: string; investedWord?: string; qtyWord?: string; priceWord?: string; boughtWord?: string; soldWord?: string; axisWidth?: number;
  } = $props();
  const money = (v: number | null | undefined) => (v === null || v === undefined ? 'n/a' : fmt(v));
  const signedMoney = (v: number) => `${v > 0 ? '+' : v < 0 ? '-' : ''}${fmt(Math.abs(v))}`;
  const signedPct = (v: number) => `${v > 0 ? '+' : v < 0 ? '-' : ''}${Math.abs(v).toFixed(1)}%`;
  const qtyText = (n: number) => qty(n);
  const dayText = (d: string | null | undefined) => (d ? dayFmt(d) : 'n/a');
  const dir = (v: number) => (Math.abs(v) < 1e-12 ? 'flat' : v > 0 ? 'up' : 'down');

  const W = 1000;
  type Win = '30d' | '90d' | 'all';
  const WIN: { key: Win; label: string; days: number | null }[] = [{ key: '30d', label: '30D', days: 30 }, { key: '90d', label: '90D', days: 90 }, { key: 'all', label: 'All', days: null }];
  const span = $derived(days.length ? (Date.parse(days[days.length - 1].day) - Date.parse(days[0].day)) / 86_400_000 : 0);
  let chosen = $state<Win | null>(null);
  const win = $derived<Win>(chosen ?? (span > 90 ? '90d' : 'all'));
  const shown = $derived.by(() => {
    const w = WIN.find((x) => x.key === win)!;
    if (w.days === null || !days.length) return days;
    const end = Date.parse(days[days.length - 1].day);
    return days.filter((d) => Date.parse(d.day) >= end - w.days! * 86_400_000);
  });
  const n = $derived(shown.length);
  let cursor = $state<number | null>(null);
  const at = $derived(cursor !== null && cursor >= 0 && cursor < n ? cursor : n - 1);
  const pt = $derived(shown[at] ?? null);

  const geo = $derived.by(() => {
    if (n < 2) return null;
    const vs = shown.flatMap((d) => [d.value, d.invested]);
    let lo = Math.min(...vs), hi = Math.max(...vs);
    if (hi === lo) { hi = hi * 1.05 || 1; lo = lo * 0.95; }
    const pad = (hi - lo) * 0.12;
    const top = hi + pad, bot = Math.max(0, lo - pad);
    const t0 = Date.parse(shown[0].day), t1 = Date.parse(shown[n - 1].day);
    const x = (day: string) => ((Date.parse(day) - t0) / (t1 - t0 || 1)) * W;
    const y = (v: number) => ((top - v) / (top - bot)) * height;
    const line = (f: (d: PositionDay) => number) => shown.map((d, i) => `${i ? 'L' : 'M'}${x(d.day).toFixed(1)} ${y(f(d)).toFixed(1)}`).join(' ');
    const byDay = new Map(shown.map((d) => [d.day, d]));
    const pins = trades.filter((t) => byDay.has(t.day)).map((t) => {
      const d = byDay.get(t.day)!;
      return { key: `trade-${t.at}`, side: t.side, left: (x(t.day) / W) * 100, top: (y(d.value) / height) * 100,
        label: `${t.side === 'buy' ? boughtWord : soldWord} ${qtyText(Math.abs(t.qty_delta))}${t.price !== null ? ` at ${money(t.price)}` : ''} on ${dayText(t.day)}${t.book ? `, ${t.book}` : ''}` };
    });
    const grid = [hi, (hi + lo) / 2, lo].map((v) => ({ v, y: y(v) }));
    return { value: line((d) => d.value), invested: line((d) => d.invested), x, y, grid, pins };
  });
  const ticks = $derived(n >= 2 ? [shown[0].day, shown[Math.floor((n - 1) / 2)].day, shown[n - 1].day] : []);
  const carried = $derived(pt ? !!pt.priced_on && pt.priced_on < pt.day : false);
  const pnlPct = $derived(pt && pt.invested > 0 ? (pt.pnl / pt.invested) * 100 : null);

  function move(e: PointerEvent) {
    const area = (e.currentTarget as HTMLElement).querySelector('.area');
    if (!area || n < 2 || !geo) return;
    const r = area.getBoundingClientRect();
    const f = Math.max(0, Math.min(1, (e.clientX - r.left) / r.width));
    let best = 0;
    for (let i = 1; i < n; i++) if (Math.abs(geo.x(shown[i].day) / W - f) < Math.abs(geo.x(shown[best].day) / W - f)) best = i;
    cursor = best;
  }
  function key(e: KeyboardEvent) {
    const step = e.shiftKey ? 10 : 1;
    const go: Record<string, () => number | null> = { ArrowLeft: () => Math.max(0, at - step), ArrowRight: () => Math.min(n - 1, at + step), Home: () => 0, End: () => null };
    if (!(e.key in go)) return;
    e.preventDefault();
    cursor = go[e.key]();
  }
</script>

<figure class="vh" data-component="ValueHeldChart" data-points={n} style:--axis={`${axisWidth}px`}>
  <div class="bar">
    <div class="tabs" role="group" aria-label="Chart window">
      {#each WIN as w (w.key)}<button type="button" class="tab" data-window={w.key} aria-pressed={win === w.key} onclick={() => { chosen = w.key; cursor = null; }}>{w.label}</button>{/each}
    </div>
    <p class="t-caption legend" aria-hidden="true"><span class="sw ink"></span>{valueWord}<span class="sw dash"></span>{investedWord}</p>
  </div>
  {#if geo && pt}
    <div class="readout" data-vh-readout aria-live="off">
      <span class="t-caption when">{dayText(pt.day)}{cursor === null ? ' · latest' : ''}</span>
      <dl>
        <div><dt class="t-caption">{qtyWord}</dt><dd class="t-data">{qtyText(pt.qty)}</dd></div>
        <div><dt class="t-caption">{priceWord}</dt><dd class="t-data">{money(pt.price)}{#if carried}<span class="t-caption carry"> from {dayText(pt.priced_on)}</span>{/if}</dd></div>
        <div><dt class="t-caption">{valueWord}</dt><dd class="t-data">{money(pt.value)}</dd></div>
        <div><dt class="t-caption">{investedWord}</dt><dd class="t-data">{money(pt.invested)}</dd></div>
        <div><dt class="t-caption">P&amp;L</dt><dd class="t-data pnl" data-dir={dir(pt.pnl)}>{signedMoney(pt.pnl)}{#if pnlPct !== null}&nbsp;({signedPct(pnlPct)}){/if}</dd></div>
      </dl>
      {#if (pt.books?.length ?? 0) > 1}
        <p class="t-caption books">{(pt.books ?? []).map((b) => `${books[b.portfolio_id] ?? 'A book'} ${qtyText(b.qty)}, ${money(b.value)}`).join(' · ')}</p>
      {/if}
    </div>
    <div class="plot" style:height={`${height}px`} role="slider" tabindex="0"
      aria-label={`${valueWord}, day by day. Left and Right move along the line, Home and End jump to the ends.`}
      aria-valuemin={0} aria-valuemax={n - 1} aria-valuenow={at}
      aria-valuetext={`${dayText(pt.day)}: held ${qtyText(pt.qty)} worth ${money(pt.value)}, put in ${money(pt.invested)}, ${pt.pnl >= 0 ? 'up' : 'down'} ${money(Math.abs(pt.pnl))}`}
      onpointermove={move} onpointerdown={move} onpointerleave={(e) => { if (e.pointerType === 'mouse') cursor = null; }} onkeydown={key}>
      <div class="area">
        <svg viewBox={`0 0 ${W} ${height}`} preserveAspectRatio="none" aria-hidden="true" focusable="false">
          {#each geo.grid as g, i (i)}<line class="grid" x1="0" x2={W} y1={g.y} y2={g.y} />{/each}
          <path class="inv" data-invested d={geo.invested} />
          {#key win}<g class="draw"><path class="ink" d={geo.value} /></g>{/key}
        </svg>
        {#if cursor !== null}<i class="hair" style:left={`${(geo.x(pt.day) / W) * 100}%`} aria-hidden="true"></i>{/if}
        <i class="dot" class:latest={cursor === null} style:left={`${(geo.x(pt.day) / W) * 100}%`} style:top={`${(geo.y(pt.value) / height) * 100}%`} aria-hidden="true"></i>
        {#key win}
          {#each geo.pins as m, i (m.key)}
            <span class="pin t-micro" class:lit={hot === m.key} data-mark={m.key} data-side={m.side} style:left={`${m.left}%`} style:top={`${m.top}%`} style:--i={i}
              title={m.label} aria-hidden="true" onpointerenter={() => (hot = m.key)} onpointerleave={() => (hot = null)}>{m.side === 'buy' ? 'B' : 'S'}</span>
          {/each}
        {/key}
      </div>
      {#each geo.grid as g, i (i)}<span class="ylab t-micro" style:top={`${(g.y / height) * 100}%`} aria-hidden="true">{money(g.v)}</span>{/each}
    </div>
    <p class="axis t-micro" aria-hidden="true">{#each ticks as tk, i (i)}<span>{dayText(tk)}</span>{/each}</p>
    {#if geo.pins.length}<ul class="sr-only">{#each geo.pins as m (m.key)}<li>{m.label}</li>{/each}</ul>{/if}
  {:else}
    <div class="empty" style:height={`${height}px`}><p class="t-secondary">One day held so far; the line grows with each day's price.</p></div>
  {/if}
</figure>

<style>
  .vh { margin: 0; display: grid; gap: var(--size-2); min-width: 0; }
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-2) var(--size-4); }
  .tabs { display: flex; gap: var(--size-4); }
  .tab { position: relative; height: var(--size-8); padding: 0; color: var(--fg-muted); font-family: var(--font-ui); font-size: var(--text-label); font-weight: 500; letter-spacing: 0; cursor: pointer; }
  .tab[aria-pressed="true"] { color: var(--fg); }
  .tab[aria-pressed="true"]::after { content: ""; position: absolute; left: 0; right: 0; bottom: 0; height: 2px; background: var(--fg); }
  @media (width < 1024px) { .tab { height: var(--row-touch, 44px); } }
  .legend { display: inline-flex; align-items: center; gap: var(--size-2); margin: 0; color: var(--fg-muted); }
  .sw { display: inline-block; width: 16px; height: 0; border-top: 2px solid var(--fg); }
  .sw.dash { border-top: 1px dashed var(--fg-muted); margin-left: var(--size-2); }
  .readout { display: grid; gap: var(--size-1); }
  .when { color: var(--fg-muted); }
  dl { display: flex; flex-wrap: wrap; gap: var(--size-1) var(--size-5); margin: 0; }
  dl div { display: grid; }
  dt { color: var(--fg-muted); }
  dd { margin: 0; }
  .carry { color: var(--fg-muted); }
  .pnl[data-dir="up"] { color: var(--fg-success); }
  .pnl[data-dir="down"] { color: var(--fg-danger); }
  .books { margin: 0; color: var(--fg-muted); }
  .plot { position: relative; cursor: crosshair; touch-action: pan-y; outline: none; border-radius: var(--radius-md); }
  .plot:focus-visible { outline: 2px solid var(--ring); outline-offset: 6px; }
  .area { position: absolute; inset: 0 var(--axis, 72px) 0 12px; }
  svg { display: block; width: 100%; height: 100%; overflow: visible; }
  .grid { stroke: var(--chart-grid, var(--border-subtle)); stroke-width: 1; vector-effect: non-scaling-stroke; }
  .inv { fill: none; stroke: var(--fg-muted); stroke-width: 1.25; stroke-dasharray: 5 4; vector-effect: non-scaling-stroke; }
  .ink { fill: none; stroke: var(--chart-ink, var(--fg)); stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; vector-effect: non-scaling-stroke; }
  .ylab { font-family: var(--font-figure); position: absolute; right: 0; width: calc(var(--axis, 72px) - 8px); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; translate: 0 -50%; color: var(--chart-label, var(--fg-muted)); pointer-events: none; }
  .hair { position: absolute; top: 0; bottom: 0; width: 1px; margin-left: -0.5px; background: var(--fg); opacity: 0.35; pointer-events: none; }
  .dot { position: absolute; width: 8px; height: 8px; margin: -4px 0 0 -4px; border-radius: var(--radius-pill); background: var(--fg); box-shadow: 0 0 0 3px var(--bg-app); pointer-events: none; }
  .dot.latest { background: var(--chart-5, var(--solid)); }
  .axis { display: flex; justify-content: space-between; margin: 0 var(--axis, 72px) 0 12px; color: var(--chart-label, var(--fg-muted)); }
  .pin { position: absolute; display: grid; place-items: center; width: 18px; height: 18px; margin: -26px 0 0 -9px; border-radius: var(--radius-pill); background: var(--fg); color: var(--bg-app); font-weight: 500; z-index: 1; transition: scale var(--motion-base) var(--ease-in-place); }
  .pin::after { content: ""; position: absolute; left: 50%; top: 100%; width: 1px; height: 8px; background: var(--fg); }
  .pin[data-side="sell"] { background: var(--fg-danger); }
  .pin[data-side="sell"]::after { background: var(--fg-danger); }
  .pin.lit { box-shadow: 0 0 0 3px var(--bg-app), 0 0 0 5px var(--fg); scale: 1.15; }
  .empty { display: grid; place-items: center; border-top: 1px solid var(--border-subtle); border-bottom: 1px solid var(--border-subtle); color: var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) {
    .draw { animation: asset-draw 640ms var(--ease-studio) both; }
    .pin { animation: asset-pin 360ms var(--ease-spring) backwards; animation-delay: calc(640ms + var(--i) * 90ms); }
  }
  @keyframes -global-asset-draw { from { clip-path: inset(-8px 100% -8px 0); } to { clip-path: inset(-8px -8px -8px 0); } }
  @keyframes -global-asset-pin { from { scale: 0; opacity: 0; } to { scale: 1; opacity: 1; } }
</style>
