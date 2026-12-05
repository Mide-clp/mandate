<!--
  PriceSpark: one coin's stored prices as an engraved line (component-sparkline geometry, BookCurve's language): the
  price in ink over a hatched area, a dashed line at the price when it was added, and the latest price as a dot
  filled by direction (with the arrow and sign printed beside it on the card, never colour alone). The y domain
  holds the entry price too when it is near, so the dashed line is on the chart unless
  the coin has moved so far that it would flatten the line (then a caption says the entry is far above or below). Trace draw once per coin per session: a clip
  scales in from the left over 200 ms (transition on scale only); later mounts, keyboard arrival and reduced motion
  render it formed. With `axis` it prints the first and last day and the high and low.
  Shared by platform/ui (decision D23): words come in as props (fmt for the price, day for the axis, entryWord for
  what the dashed line is, "price when added" by default; Meme Desk passes "entry").
  Props: points ({ t: ms, p: price }[], oldest first), entry (price when added or null), height (px), axis, key
  (draw-once memory), label (the accessible sentence), fmt, day, entryWord.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { drawnOnce } from './draw';
  import { motion } from '../motion/motion.svelte';
  import { day as dayWord, price as priceWord } from './words';

  let { points, entry, height = 56, axis = false, key, label, fmt = (v: number | null) => priceWord(v), day = (t: number) => dayWord(t), entryWord = 'price when added' }: {
    points: { t: number; p: number }[]; entry: number | null; height?: number; axis?: boolean; key: string; label: string;
    fmt?: (v: number | null) => string; day?: (t: number) => string; entryWord?: string;
  } = $props();
  const price = (v: number | null) => fmt(v);
  const W = 300;
  const uid = $props.id();
  const geo = $derived.by(() => {
    if (points.length < 2) return null;
    const ps = points.map((x) => x.p);
    // The entry joins the domain only when it sits near the stored prices; a coin down 98% would otherwise
    // flatten its own line against the floor. Then the dashed line is left off and the caption says why.
    const plo = Math.min(...ps), phi = Math.max(...ps), span = phi - plo || phi * 0.1;
    const near = entry !== null && entry > 0 && entry >= plo - span * 2 && entry <= phi + span * 2;
    const all = near ? [...ps, entry!] : ps;
    let lo = Math.min(...all), hi = Math.max(...all);
    // A floor on the span (6 percent of the middle), so a quiet coin's noise is not drawn as a storm.
    const mid = (lo + hi) / 2, min = mid * 0.06;
    if (hi - lo < min) { lo = mid - min / 2; hi = mid + min / 2; }
    const pad = (hi - lo) * 0.1 || hi * 0.05 || 1;
    const t0 = points[0].t, t1 = points[points.length - 1].t;
    const x = (t: number) => (t1 === t0 ? W / 2 : ((t - t0) / (t1 - t0)) * W);
    const y = (v: number) => height - 3 - ((v - lo + pad) / (hi - lo + 2 * pad)) * (height - 6);
    const line = points.map((q, i) => `${i ? 'L' : 'M'}${x(q.t).toFixed(1)} ${y(q.p).toFixed(1)}`).join(' ');
    const last = points[points.length - 1];
    return {
      line, area: `${line} L${W} ${height} L0 ${height} Z`, entryY: near ? y(entry!) : null, off: entry !== null && entry > 0 && !near ? (entry > phi ? 'above' : 'below') : null,
      end: { left: (x(last.t) / W) * 100, top: (y(last.p) / height) * 100 }, up: entry !== null ? last.p >= entry : null,
      lo: Math.min(...ps), hi: Math.max(...ps), first: t0, lastT: t1,
    };
  });

  let state = $state<'false' | 'drawing' | 'true'>('true');
  onMount(() => {
    const keyboard = document.documentElement.dataset.input === 'keyboard';
    if (points.length < 2 || motion.reduced || keyboard || !drawnOnce(`wl:${key}:${axis ? 'big' : 'card'}`)) return;
    state = 'false';
    let r1 = 0, r2 = 0;
    r1 = requestAnimationFrame(() => { r2 = requestAnimationFrame(() => { state = 'drawing'; }); });
    const done = setTimeout(() => { state = 'true'; }, 330);
    return () => { cancelAnimationFrame(r1); cancelAnimationFrame(r2); clearTimeout(done); };
  });
</script>

{#if geo}
  <figure class="spark" data-component="PriceSpark" data-drawn={state} data-points={points.length}>
    <div class="plot" style:height={`${height}px`} role="img" aria-label={label}>
      <svg viewBox={`0 0 ${W} ${height}`} preserveAspectRatio="none" role="presentation" focusable="false">
        <defs>
          <pattern id={`${uid}-h`} width="4" height="4" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><line x1="0" y1="0" x2="0" y2="4" /></pattern>
          <clipPath id={`${uid}-c`}><rect class="reveal" x="0" y="-4" width={W} height={height + 8} /></clipPath>
        </defs>
        <g clip-path={`url(#${uid}-c)`}>
          <path class="area" d={geo.area} fill={`url(#${uid}-h)`} />
          {#if geo.entryY !== null}<line class="entry" x1="0" x2={W} y1={geo.entryY} y2={geo.entryY} />{/if}
          <path class="ink" d={geo.line} />
        </g>
      </svg>
      <i class="dot" class:up={geo.up === true} class:down={geo.up === false} style:left={`${geo.end.left}%`} style:top={`${geo.end.top}%`}></i>
    </div>
    {#if geo.off}<p class="off t-micro">{axis ? `The ${entryWord}, ${price(entry)}, is far ${geo.off} this range.` : `The ${entryWord} is far ${geo.off} this range`}</p>{/if}
    {#if axis}
      <figcaption class="axis t-micro">
        <span>{day(geo.first)}</span>
        {#if !geo.off}<span class="key"><i class="k-entry"></i>{entryWord}{#if entry !== null}, {price(entry)}{/if}</span>{/if}
        <span>{day(geo.lastT)}</span>
      </figcaption>
      <p class="range t-micro">Low {price(geo.lo)} · high {price(geo.hi)}</p>
    {/if}
  </figure>
{:else}
  <p class="none t-caption" style:min-height={`${height}px`}>{points.length === 1 ? 'One price so far; the line starts with the next.' : 'No prices yet.'}</p>
{/if}

<style>
  .spark { margin: 0; display: grid; gap: var(--size-2); min-width: 0; }
  .plot { position: relative; }
  svg { display: block; width: 100%; height: 100%; overflow: visible; }
  pattern line { stroke: var(--fg); stroke-width: 0.6; opacity: 0.28; }
  .area { stroke: none; }
  .entry { stroke: var(--fg-muted); stroke-width: 1; stroke-dasharray: 3 3; vector-effect: non-scaling-stroke; }
  .ink { fill: none; stroke: var(--fg); stroke-width: 1.75; stroke-linejoin: round; stroke-linecap: round; vector-effect: non-scaling-stroke; }
  .dot { position: absolute; width: 8px; height: 8px; margin: -4px 0 0 -4px; border-radius: var(--radius-pill); background: var(--fg); box-shadow: 0 0 0 3px var(--bg-app); }
  .dot.up { background: var(--fg-success); }
  .dot.down { background: var(--fg-danger); }
  .reveal { transform-box: fill-box; transform-origin: left; }
  [data-drawn="false"] .reveal { scale: 0 1; }
  [data-drawn="false"] .dot { opacity: 0; }
  [data-drawn="drawing"] .reveal { scale: 1 1; transition: scale var(--motion-enter) var(--ease-enter); }
  [data-drawn="drawing"] .dot { opacity: 1; transition: opacity var(--motion-fast) linear 200ms; }
  .axis { display: flex; justify-content: space-between; gap: var(--size-3); color: var(--fg-muted); }
  .key { display: inline-flex; align-items: center; gap: 6px; white-space: normal; text-align: center; }
  .k-entry { width: 14px; flex: none; border-top: 1px dashed var(--fg-muted); }
  .range, .off { margin: 0; color: var(--fg-muted); }
  .none { display: flex; align-items: center; margin: 0; color: var(--fg-muted); }
</style>
