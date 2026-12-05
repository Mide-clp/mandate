<!--
  Funnel: how the mandate decides, drawn as a pipeline through three gates in isometric 3D (look for new coins, quick
  screen and safety checks, deep dive and rating), each gate smaller than the last. Dots stream from the left; how
  far they get follows today's counts, so if nothing was screened every dot stops at the first gate, and a dot that
  makes it through all three lands on "You decide". The stream runs only while the mandate runs and new finds exist.
  Under reduced motion the dots stand still at the gates they reached. Each count is printed under its gate.
  Props: stages ({ label, n }[] for the three gates), live (the mandate is running).
-->
<script lang="ts">
  let { stages, live }: { stages: { label: string; n: number | null }[]; live: boolean } = $props();
  const GX = [150, 330, 510];
  const GH = [64, 48, 34];
  /** Eight dots, each assigned the last gate it passes, in proportion to the counts. */
  const dots = $derived.by(() => {
    const [a, b, c] = stages.map((s) => s.n ?? 0);
    if (!a) return [];
    const reach = (k: number) => Math.round((k / a) * 8);
    const past1 = Math.min(8, reach(b)), past2 = Math.min(past1, reach(c));
    return Array.from({ length: 8 }, (_, i) => ({ i, stop: i < past2 ? 3 : i < past1 ? 2 : 1 }));
  });
</script>

<div class="funnel" class:live={live && dots.length > 0} data-component="Funnel">
  <svg viewBox="0 0 640 120" role="presentation" focusable="false">
    <line class="pipe" x1="20" y1="64" x2="552" y2="64" />
    {#each GX as x, g (g)}
      {@const h = GH[g]}
      {@const d = 14}
      <g class="gate" style:--g={g}>
        <path class="side" d={`M${x + 10} ${64 - h / 2} l${d} ${-d} v${h} l${-d} ${d} Z`} />
        <path class="top" d={`M${x - 10} ${64 - h / 2} l${d} ${-d} h20 l${-d} ${d} Z`} />
        <rect class="front" x={x - 10} y={64 - h / 2} width="20" height={h} />
        <rect class="slot" x={x - 2} y={64 - h / 4} width="4" height={h / 2} />
      </g>
    {/each}
    <g class="dots">
      {#each dots as d (d.i)}<circle class={`dot s${d.stop}`} cx="20" cy="64" r="3.2" style:--i={d.i} />{/each}
    </g>
    <text class="end" x="560" y="68">You decide</text>
  </svg>
  <ol class="counts">
    {#each stages as s, g (g)}
      <li style:left={`${(GX[g] / 640) * 100}%`}><b class="t-data">{s.n ?? 'not known'}</b><span>{s.label}</span></li>
    {/each}
  </ol>
</div>

<style>
  .funnel { position: relative; padding-bottom: 44px; }
  svg { display: block; width: 100%; height: auto; overflow: visible; }
  .pipe { stroke: currentColor; stroke-width: 1; stroke-dasharray: 2 4; opacity: 0.5; }
  .front { fill: var(--fg); stroke: currentColor; stroke-width: 1.2; }
  .top { fill: currentColor; opacity: 0.55; }
  .side { fill: currentColor; opacity: 0.28; }
  .slot { fill: currentColor; opacity: 0.85; }
  .dot { fill: var(--fg-danger); }
  .end { fill: currentColor; font-family: var(--font-mono); font-size: var(--text-micro); opacity: 0.8; }
  .counts { position: absolute; left: 0; right: 0; bottom: 0; margin: 0; padding: 0; list-style: none; height: 40px; }
  .counts li { position: absolute; translate: -50% 0; display: grid; justify-items: center; white-space: nowrap; }
  .counts b { font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; }
  .counts span { font-size: var(--text-micro); letter-spacing: var(--tracking-label); text-transform: uppercase; opacity: 0.72; }
  /* At rest (reduced motion, or nothing running) each dot waits at the last gate it reached. */
  .dot.s1 { transform: translateX(118px); }
  .dot.s2 { transform: translateX(298px); }
  .dot.s3 { transform: translateX(478px); }
  .dot { opacity: 0.9; }
  @media (prefers-reduced-motion: no-preference) {
    .live .dot.s1 { animation: flow-stop1 4800ms linear infinite both; }
    .live .dot.s2 { animation: flow-stop2 4800ms linear infinite both; }
    .live .dot.s3 { animation: flow-all 4800ms linear infinite both; }
    .funnel.live .dot.dot { animation-delay: calc(var(--i) * 600ms); } /* outranks the shorthands above */
    .gate { transition: translate 260ms var(--ease-studio); }
    :global(.pop:hover) .gate { translate: 0 calc(var(--g) * -3px - 3px); }
  }
  @keyframes -global-flow-stop1 { 0% { transform: translateX(0); opacity: 0; } 6% { opacity: 1; } 26% { transform: translateX(124px); opacity: 1; } 34% { transform: translateX(126px); opacity: 0; } 100% { transform: translateX(126px); opacity: 0; } }
  @keyframes -global-flow-stop2 { 0% { transform: translateX(0); opacity: 0; } 6% { opacity: 1; } 56% { transform: translateX(304px); opacity: 1; } 64% { transform: translateX(306px); opacity: 0; } 100% { transform: translateX(306px); opacity: 0; } }
  @keyframes -global-flow-all { 0% { transform: translateX(0); opacity: 0; } 6% { opacity: 1; } 90% { transform: translateX(528px); opacity: 1; } 100% { transform: translateX(532px); opacity: 0; } }
</style>
