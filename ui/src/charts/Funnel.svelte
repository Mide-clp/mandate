<!--
  Funnel: how work passes a pipeline of gates, drawn in isometric 3D (from the research Home desk's Funnel), each gate
  smaller than the last. Dots stream from the left; how far they get follows the counts, so if nothing passed the
  first gate every dot stops there, and a dot that passes them all lands on the end word. The stream runs only while
  live. Under reduced motion the dots stand still at the gates they reached. Each count is printed under its gate.
  Shared by platform/ui (decision D23): any number of gates (Meme Desk's PipelineFunnel passes five: signals, screened,
  watching, open, closed), the end word is a prop, and the flow is one keyframe driven by each dot's own distance.
  Props: stages ({ label, n }[], the gates in order), live (stream the dots), endWord, dots (how many, default 8).
-->
<script lang="ts">
  let { stages, live, endWord = 'You decide', dots: count = 8 }: { stages: { label: string; n: number | null }[]; live: boolean; endWord?: string; dots?: number } = $props();
  const W = 640, START = 20, END_X = 552;
  const g = $derived(Math.max(1, stages.length));
  const GX = $derived(Array.from({ length: g }, (_, i) => Math.round(140 + (i * (500 - 140)) / Math.max(1, g - 1))));
  const GH = $derived(Array.from({ length: g }, (_, i) => Math.round(64 - (i * 32) / Math.max(1, g - 1))));
  /** Each dot gets the last gate it reaches, in proportion to the counts. */
  const dots = $derived.by(() => {
    const ns = stages.map((s) => s.n ?? 0);
    if (!ns[0]) return [];
    const past = ns.map((n) => Math.min(count, Math.round((n / ns[0]) * count)));
    for (let k = 1; k < past.length; k++) past[k] = Math.min(past[k], past[k - 1]);
    return Array.from({ length: count }, (_, i) => {
      let reached = 0;
      for (let k = 1; k < past.length; k++) if (i < past[k]) reached = k;
      const all = reached === g - 1 && i < past[g - 1];
      const rest = all ? END_X - START : GX[reached] - 12 - START;
      return { i, reached, all, rest };
    });
  });
  const sentence = $derived(stages.map((s) => `${s.n ?? 'n/a'} ${s.label}`).join(', '));
</script>

<div class="funnel" class:streaming={live && dots.length > 0} data-component="Funnel" role="img" aria-label={sentence}>
  <svg viewBox={`0 0 ${W} 120`} role="presentation" focusable="false" aria-hidden="true">
    <line class="pipe" x1={START} y1="64" x2={END_X} y2="64" />
    {#each GX as x, k (k)}
      {@const h = GH[k]}
      {@const d = 14}
      <g class="gate" style:--g={k}>
        <path class="side" d={`M${x + 10} ${64 - h / 2} l${d} ${-d} v${h} l${-d} ${d} Z`} />
        <path class="top" d={`M${x - 10} ${64 - h / 2} l${d} ${-d} h20 l${-d} ${d} Z`} />
        <rect class="front" x={x - 10} y={64 - h / 2} width="20" height={h} />
        <rect class="slot" x={x - 2} y={64 - h / 4} width="4" height={h / 2} />
      </g>
    {/each}
    <g class="dots">
      {#each dots as d (d.i)}<circle class="dot" class:through={d.all} cx={START} cy="64" r="3.2" style:--i={d.i} style:--x={`${d.rest}px`} />{/each}
    </g>
    <text class="end" x={END_X + 8} y="68">{endWord}</text>
  </svg>
  <ol class="counts">
    {#each stages as s, k (k)}
      <li style:left={`${(GX[k] / W) * 100}%`}><span class="cnt t-data">{s.n ?? 'n/a'}</span><span class="lab">{s.label}</span></li>
    {/each}
  </ol>
</div>

<style>
  .funnel { position: relative; padding-bottom: 44px; max-width: 960px; color: var(--fg); }
  svg { display: block; width: 100%; height: auto; overflow: visible; }
  .pipe { stroke: currentColor; stroke-width: 1; stroke-dasharray: 2 4; opacity: 0.5; }
  .front { fill: var(--fg); stroke: currentColor; stroke-width: 1.2; }
  .top { fill: currentColor; opacity: 0.55; }
  .side { fill: currentColor; opacity: 0.28; }
  .slot { fill: currentColor; opacity: 0.85; }
  .dot { fill: var(--fg-danger); opacity: 0.9; translate: var(--x) 0; }
  .dot.through { fill: var(--fg-success); }
  .end { fill: currentColor; font-family: var(--font-figure); font-variant-numeric: var(--figure-numeric); font-size: var(--text-micro); opacity: 0.8; }
  .counts { position: absolute; left: 0; right: 0; bottom: 0; margin: 0; padding: 0; list-style: none; height: 40px; }
  .counts li { position: absolute; translate: -50% 0; display: grid; justify-items: center; white-space: nowrap; }
  .counts .cnt { font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; color: var(--fg); }
  .counts .lab { font-size: var(--text-micro); letter-spacing: var(--label-tracking); text-transform: var(--label-case); color: var(--fg-muted); }
  @media (width < 640px) { .counts .cnt { font-size: var(--text-body); line-height: var(--text-body-lh); } .counts .lab { font-size: 9px; letter-spacing: 0; } }
  @media (prefers-reduced-motion: no-preference) {
    .streaming .dot { animation: flow-to 4800ms linear infinite both; animation-delay: calc(var(--i) * 600ms); }
    .gate { transition: translate 260ms var(--ease-studio); }
    :global(.pop:hover) .gate { translate: 0 calc(var(--g) * -3px - 3px); }
  }
  @keyframes -global-flow-to { 0% { translate: 0 0; opacity: 0; } 6% { opacity: 1; } 80% { translate: var(--x) 0; opacity: 1; } 90%, 100% { translate: var(--x) 0; opacity: 0; } }
</style>
