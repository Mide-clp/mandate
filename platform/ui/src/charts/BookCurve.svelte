<!--
  BookCurve: the value of the portfolio over time, as an engraved line.
  It has a hatched area below the value, a dashed line for the money put in, and a dot at the value today.
  The first time its card scrolls into view ([data-reveal="in"] on the card), the curve wipes in from the left.
  If no card around it marks the reveal, the curve marks itself.
  On hover of the card, the end dot pulses.
  With `axis`, it prints the first and last dates and the two end values (the pop-out panel).
  A desk can give a zero line as invested, with the word "break even".
  Props: points ({ date, value, invested }[], oldest first), height (px, default 84), axis, cursor (the index of a
  point to mark: a hairline goes through it and the dot moves there, for a stage that scrubs the curve; null marks
  today), fmt (value words), day (date words), investedWord (the dashed line), label (accessible sentence).
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  import { dollars, shortDay } from './words';
  let { points, height = 84, axis = false, cursor = null, fmt = (n: number) => dollars(n), day = (s: string) => shortDay(s), investedWord = 'put in', label }: {
    points: { date: string; value: number; invested: number }[]; height?: number; axis?: boolean; cursor?: number | null;
    fmt?: (n: number) => string; day?: (s: string) => string; investedWord?: string; label?: string;
  } = $props();
  const W = 300;
  const geo = $derived.by(() => {
    if (points.length < 2) return null;
    const all = points.flatMap((p) => [p.value, p.invested]);
    const lo = Math.min(...all), hi = Math.max(...all), pad = (hi - lo) * 0.08 || 1;
    const x = (i: number) => (i / (points.length - 1)) * W;
    const y = (v: number) => height - 4 - ((v - lo + pad) / (hi - lo + 2 * pad)) * (height - 8);
    const line = (k: 'value' | 'invested') => points.map((p, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(p[k]).toFixed(1)}`).join(' ');
    const v = line('value');
    const at = cursor !== null && cursor >= 0 && cursor < points.length ? cursor : points.length - 1;
    return { v, inv: line('invested'), area: `${v} L${W} ${height} L0 ${height} Z`, end: { left: (x(at) / W) * 100, top: (y(points[at].value) / height) * 100 } };
  });
  const usd = (n: number) => fmt(n);
  const sentence = $derived(label ?? (points.length >= 2 ? `Value from ${day(points[0].date)} to ${day(points[points.length - 1].date)}: ${usd(points[0].value)} to ${usd(points[points.length - 1].value)}, against ${usd(points[points.length - 1].invested)} ${investedWord}.` : ''));
  const uid = $props.id();
</script>

{#if geo}
  <figure class="curve" data-component="BookCurve" {@attach reveal(0)}>
    <div class="plot" style:height={`${height}px`} role="img" aria-label={sentence}>
      <svg viewBox={`0 0 ${W} ${height}`} preserveAspectRatio="none" role="presentation" focusable="false">
        <defs><pattern id={`${uid}-h`} width="4" height="4" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><line x1="0" y1="0" x2="0" y2="4" /></pattern></defs>
        <path class="area" d={geo.area} fill={`url(#${uid}-h)`} />
        <path class="inv" d={geo.inv} />
        <path class="ink" d={geo.v} />
      </svg>
      {#if cursor !== null}<i class="hair" style:left={`${geo.end.left}%`}></i>{/if}
      <i class="dot" style:left={`${geo.end.left}%`} style:top={`${geo.end.top}%`}></i>
    </div>
    {#if axis}
      <figcaption class="axis t-data">
        <span>{day(points[0].date)} · {usd(points[0].value)}</span>
        <span class="key"><i class="k-inv"></i>{investedWord}</span>
        <span>{day(points[points.length - 1].date)} · {usd(points[points.length - 1].value)}</span>
      </figcaption>
    {/if}
  </figure>
{/if}

<style>
  .curve { margin: 0; display: grid; gap: var(--size-2); }
  .plot { position: relative; }
  svg { display: block; width: 100%; height: 100%; overflow: visible; }
  pattern line { stroke: var(--fg); stroke-width: 0.6; opacity: 0.35; }
  .area { stroke: none; }
  .inv { fill: none; stroke: var(--fg-muted); stroke-width: 1; stroke-dasharray: 3 3; vector-effect: non-scaling-stroke; }
  .ink { fill: none; stroke: var(--fg); stroke-width: 1.75; stroke-linejoin: round; vector-effect: non-scaling-stroke; }
  .dot { position: absolute; width: 8px; height: 8px; margin: -4px 0 0 -4px; border-radius: var(--radius-pill); background: var(--fg); box-shadow: 0 0 0 3px var(--bg-app); }
  .hair { position: absolute; top: 0; bottom: 0; width: 1px; margin-left: -0.5px; background: var(--fg); opacity: 0.4; pointer-events: none; }
  .axis { display: flex; justify-content: space-between; gap: var(--size-3); color: var(--fg-muted); font-size: var(--text-micro); }
  .key { display: inline-flex; align-items: center; gap: 6px; }
  .k-inv { width: 14px; border-top: 1px dashed var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) {
    /* A wipe from the left, not a dash draw. The stretched viewBox keeps strokes even (non-scaling).
       Non-scaling strokes break pathLength dashes. */
    :global([data-reveal="wait"]) .plot { clip-path: inset(-8px 100% -8px 0); }
    :global([data-reveal="in"]) .plot { animation: curve-draw 1100ms 200ms var(--ease-studio) both; }
    :global(.pop:hover) .dot { animation: curve-breathe 1600ms ease-in-out infinite; }
  }
  @keyframes -global-curve-draw { from { clip-path: inset(-8px 100% -8px 0); } to { clip-path: inset(-8px -8px -8px 0); } }
  @keyframes -global-curve-breathe { 50% { scale: 1.5; } }
</style>
