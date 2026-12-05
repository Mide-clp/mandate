<!--
  BookStack: the book's value by asset as a stacked area (ValueStage's By asset view). The largest holding sits on
  the floor and each next one stacks on it; Other wears the engraved hatch of BookCurve and the unlogged rest a faint
  wash. A paper gap parts the bands, the top edge is the total in ink, and the dashed line is what was put in, so it
  reads as BookCurve split open. The scale starts at zero, as a stack must.
  The stack grows up from the floor when it is first drawn (when the stage is revealed), each band arriving 60 ms
  after the one below it, and the end dot lands once the stack is up; nothing moves under reduced motion. Hovering a band reports it through onhot and the others
  dim; a band named in `hot` (from the day detail's rows) is lit the same way.
  Props: points (BookDay, oldest first), bands (from breakdown.ts, bottom first), height (px), cursor (index or null
  for the newest), hot (a band key or null), onhot.
Shared by platform/ui (decision D23): plain points and bands (the band type is here, with shadeOf), and the stack marks itself for its first-sight
  growth. Meme Desk can stack exposure by position.
  Props: points ({ date, value, invested }[]), bands ({ key, label, shade, values }[], bottom first), height, cursor, hot, onhot.
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  type Band = { key: string; label: string; shade: number | 'other' | 'unlogged'; values: number[] };
  type BookDay = { date: string; value: number; invested: number };
  const SHADES = ['var(--chart-5)', 'var(--chart-1)', 'var(--fg-muted)', 'var(--chart-2)', 'var(--chart-4)', 'var(--chart-3)'];
  const shadeOf = (b: Pick<Band, 'shade'>) => (typeof b.shade === 'number' ? SHADES[b.shade % SHADES.length] : b.shade === 'other' ? 'var(--fg)' : 'var(--fg-muted)');

  let { points, bands, height = 236, cursor = null, hot = null, onhot }: {
    points: BookDay[]; bands: Band[]; height?: number; cursor?: number | null; hot?: string | null; onhot?: (key: string | null) => void;
  } = $props();

  const W = 300;
  const geo = $derived.by(() => {
    const n = points.length;
    if (n < 2 || !bands.length) return null;
    // Cumulative tops per band, bottom first; a negative rest is drawn as nothing (the detail still says it).
    const cum: number[][] = [];
    let below = points.map(() => 0);
    for (const b of bands) {
      const top = below.map((v, i) => v + Math.max(0, b.values[i] ?? 0));
      cum.push(top);
      below = top;
    }
    // No floor of 1: a book in SOL is a fraction of one; only an all-zero book falls back to 1.
    const hi = (Math.max(...below, ...points.map((p) => p.invested)) || 1) * 1.06;
    const x = (i: number) => (i / (n - 1)) * W;
    const y = (v: number) => height - 2 - (v / hi) * (height - 6);
    const line = (vs: number[]) => vs.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(v).toFixed(1)}`).join(' ');
    const back = (vs: number[]) => vs.map((_, j) => { const i = vs.length - 1 - j; return `L${x(i).toFixed(1)} ${y(vs[i]).toFixed(1)}`; }).join(' ');
    const floor = points.map(() => 0);
    const paths = bands.map((b, k) => {
      const top = cum[k];
      const base = k ? cum[k - 1] : floor;
      return { band: b, area: `${line(top)} ${back(base)} Z`, edge: line(top) };
    });
    const at = cursor !== null && cursor >= 0 && cursor < n ? cursor : n - 1;
    const total = below;
    return {
      paths, cum, hi, n, inv: line(points.map((p) => p.invested)), ink: line(total),
      end: { left: (x(at) / W) * 100, top: (y(total[at]) / height) * 100 },
    };
  });

  const uid = $props.id();

  /** The band under the pointer: the day nearest the pointer's x, then the band whose slice holds its y. */
  function track(node: HTMLDivElement) {
    const move = (e: PointerEvent) => {
      const g = geo;
      if (!g || !onhot) return;
      const r = node.getBoundingClientRect();
      const i = Math.round(Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * (g.n - 1));
      const v = ((height - 2 - ((e.clientY - r.top) / r.height) * height) / (height - 6)) * g.hi;
      let key: string | null = null;
      for (let k = 0; k < g.cum.length; k++) {
        const lo = k ? g.cum[k - 1][i] : 0;
        if (v >= lo && v < g.cum[k][i]) { key = g.paths[k].band.key; break; }
      }
      if (key !== hot) onhot(key);
    };
    const leave = () => { if (hot !== null) onhot?.(null); };
    node.addEventListener('pointermove', move);
    node.addEventListener('pointerleave', leave);
    return () => { node.removeEventListener('pointermove', move); node.removeEventListener('pointerleave', leave); };
  }
</script>

{#if geo}
  <figure class="stack-fig" data-component="BookStack" data-hot={hot ?? undefined} {@attach reveal(0)} aria-label={bands.map((b) => b.label).join(', ')}>
    <div class="plot" style:height={`${height}px`} {@attach track}>
      <svg viewBox={`0 0 ${W} ${height}`} preserveAspectRatio="none" role="presentation" focusable="false">
        <defs>
          <pattern id={`${uid}-h`} width="4" height="4" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><line x1="0" y1="0" x2="0" y2="4" /></pattern>
        </defs>
        <g class="stack">
          {#each geo.paths as p, k (p.band.key)}
            <g class="arrive" style:--i={k}>
              <path class="band" data-band={p.band.key} data-shade={String(p.band.shade)} data-lit={hot === null ? undefined : hot === p.band.key ? 'true' : 'false'}
                d={p.area} style:fill={p.band.shade === 'other' ? `url(#${uid}-h)` : shadeOf(p.band)} />
            </g>
          {/each}
          {#each geo.paths as p (p.band.key)}<path class="edge" d={p.edge} />{/each}
          <path class="ink" d={geo.ink} />
        </g>
        <path class="inv" d={geo.inv} />
      </svg>
      {#if cursor !== null}<i class="hair" style:left={`${geo.end.left}%`}></i>{/if}
      <i class="dot" style:left={`${geo.end.left}%`} style:top={`${geo.end.top}%`}></i>
    </div>
  </figure>
{/if}

<style>
  .stack-fig { margin: 0; display: grid; }
  .plot { position: relative; }
  svg { display: block; width: 100%; height: 100%; overflow: visible; }
  pattern line { stroke: var(--fg); stroke-width: 0.8; opacity: 0.55; }
  .band { stroke: none; transition: opacity 160ms var(--ease-enter); }
  .band[data-shade="unlogged"] { opacity: 0.18; }
  .band[data-lit="false"] { opacity: 0.28; }
  .band[data-shade="unlogged"][data-lit="false"] { opacity: 0.08; }
  .band[data-lit="true"][data-shade="unlogged"] { opacity: 0.32; }
  /* The paper gap between bands: each band's top edge in the page colour. */
  .edge { fill: none; stroke: var(--bg-app); stroke-width: 2; vector-effect: non-scaling-stroke; }
  .ink { fill: none; stroke: var(--fg); stroke-width: 1.5; stroke-linejoin: round; vector-effect: non-scaling-stroke; }
  .inv { fill: none; stroke: var(--fg); stroke-width: 1; stroke-dasharray: 3 3; opacity: 0.7; vector-effect: non-scaling-stroke; }
  .dot { position: absolute; width: 8px; height: 8px; margin: -4px 0 0 -4px; border-radius: var(--radius-pill); background: var(--fg); box-shadow: 0 0 0 3px var(--bg-app); pointer-events: none; }
  .hair { position: absolute; top: 0; bottom: 0; width: 1px; margin-left: -0.5px; background: var(--fg); opacity: 0.4; pointer-events: none; }
  .stack { transform-box: view-box; transform-origin: 0 100%; }
  @media (prefers-reduced-motion: no-preference) {
    /* Held flat until the stage is revealed, then the whole stack rises off the floor (the bands keep their order as
       it grows) while each band fades in a beat after the one below it. */
    :global([data-reveal="wait"]) .stack { scale: 1 0; }
    :global([data-reveal="in"]) .stack { animation: pf-band-grow 720ms var(--ease-studio) both; }
    :global([data-reveal="in"]) .dot { animation: pf-band-in 300ms 560ms var(--ease-enter) backwards; }
    :global([data-reveal="in"]) .arrive { animation: pf-band-in 360ms calc(var(--i, 0) * 60ms) var(--ease-enter) backwards; }
  }
  @keyframes -global-pf-band-grow { from { scale: 1 0; } }
  @keyframes -global-pf-band-in { from { opacity: 0; } }
</style>
