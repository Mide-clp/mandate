<!--
  SpendFlow: how a dollar is counted, drawn as four isometric stations on one line (priced when it runs, added up by
  UTC day, checked against the bills, stopped at the daily budget). A coin travels the line on a loop and each
  station lifts as the coin reaches it, so the order reads without words; the words sit under each station anyway.
  The last station is a gate whose bar drops when the day is spent (capped). The coin runs only while the mandate
  runs; under reduced motion it waits at the first station. Drawn in currentColor, so it reads on the ink card.
  Props: live (the mandate is running), capped (today's budget is spent), cap (formatted daily budget, printed over the gate).
-->
<script lang="ts">
  let { live, capped = false, cap }: { live: boolean; capped?: boolean; cap: string } = $props();
  const X = [70, 230, 390, 550];
  const LABELS = ['Priced', 'Added up', 'Checked', 'Capped'];
</script>

<div class="spendflow" class:sf-live={live} class:sf-capped={capped} data-component="SpendFlow">
  <svg viewBox="0 0 640 116" role="presentation" focusable="false">
    <line class="rail" x1="20" y1="70" x2="620" y2="70" />
    {#each X as x, i (i)}
      <g class="st" style:--d={`${Math.round(((x - 20) / 560) * 4800) - 200}ms`}>
        <g class="lift">
          <path class="side" d={`M${x + 18} ${46} l12 -12 v34 l-12 12 Z`} />
          <path class="top" d={`M${x - 18} ${46} l12 -12 h36 l-12 12 Z`} />
          <rect class="front" x={x - 18} y="46" width="36" height="34" />
          <text class="n" x={x} y="66">0{i + 1}</text>
        </g>
      </g>
    {/each}
    <rect class="bar" x="586" y="30" width="6" height="40" />
    <text class="n" x="589" y="22">{cap}</text>
    <g class="coin"><circle cx="20" cy="70" r="6" /><circle class="hole" cx="20" cy="70" r="2" /></g>
  </svg>
  <ol class="labels">
    {#each LABELS as l, i (i)}<li style:left={`${(X[i] / 640) * 100}%`}>{l}</li>{/each}
  </ol>
</div>

<style>
  .spendflow { position: relative; padding-bottom: var(--size-8); }
  svg { display: block; width: 100%; height: auto; overflow: visible; }
  .rail { stroke: currentColor; stroke-width: 1; stroke-dasharray: 2 4; opacity: 0.5; }
  .front { fill: var(--fg); stroke: currentColor; stroke-width: 1.2; }
  .top { fill: currentColor; opacity: 0.55; }
  .side { fill: currentColor; opacity: 0.28; }
  .n { fill: currentColor; font-family: var(--font-mono); font-size: var(--text-micro); text-anchor: middle; }
  .bar { fill: var(--fg-danger); transform-box: fill-box; transform-origin: 50% 100%; scale: 1 0.2; }
  .sf-capped .bar { scale: 1 1; }
  .coin { fill: var(--fg-danger); }
  .hole { fill: var(--fg); }
  .labels { position: absolute; left: 0; right: 0; bottom: 0; margin: 0; padding: 0; list-style: none; height: var(--size-6); font-size: var(--text-label); line-height: var(--text-label-lh); }
  .labels li { position: absolute; translate: -50% 0; white-space: nowrap; opacity: 0.8; }

  @media (prefers-reduced-motion: no-preference) {
    .sf-live .coin { animation: money-coin-run 4800ms linear infinite; }
    .sf-live .lift { animation: money-station-lift 4800ms var(--ease-studio) infinite; animation-delay: var(--d); }
    .bar { transition: scale 300ms var(--ease-studio); }
    :global(.pop:hover) .spendflow:not(.sf-capped) .bar { scale: 1 0.6; }
  }
  @keyframes -global-money-coin-run { from { translate: 0 0; } 92% { opacity: 1; } to { translate: 560px 0; opacity: 0; } }
  @keyframes -global-money-station-lift { 0% { translate: 0 0; } 6% { translate: 0 -6px; } 16%, 100% { translate: 0 0; } }
</style>
