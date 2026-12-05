<!--
  ScoreDial: the strongest case as a gauge (Research desk card "Strongest case"). The outer arc is the evidence score
  out of 100, drawn from the left the first time the card rises into view; the inner arc is the chance it is right,
  out of 10 in 10, with a tick where the call sits. Both read left to right, so a longer arc is a better case. The
  name sits under the dial. On hover of the card the chance tick leans out a little to say it can be opened.
  Props: score (0 to 100, or null), chance (0 to 1, or null), name.
-->
<script lang="ts">
  let { score, chance, name }: { score: number | null; chance: number | null; name: string } = $props();
  // A half circle from the left (180 deg) to the right (0 deg); length of a unit-radius half arc is pi.
  const R1 = 48, R2 = 36;
  const arc = (r: number) => `M ${60 - r} 60 A ${r} ${r} 0 0 1 ${60 + r} 60`;
  const s = $derived(Math.max(0, Math.min(1, (score ?? 0) / 100)));
  const c = $derived(Math.max(0, Math.min(1, chance ?? 0)));
  const tick = $derived.by(() => { const a = Math.PI * (1 - c); return { x: 60 + R2 * Math.cos(a), y: 60 - R2 * Math.sin(a), a: 90 - c * 180 }; });
</script>

<div class="dial" data-component="ScoreDial">
  <svg viewBox="0 0 120 66" role="presentation" focusable="false">
    <path class="track" d={arc(R1)} />
    <path class="track thin" d={arc(R2)} />
    {#if score !== null}<path class="score" d={arc(R1)} pathLength="100" style:--len={s * 100} />{/if}
    {#if chance !== null}
      <path class="chance" d={arc(R2)} pathLength="100" style:--len={c * 100} />
      <g class="tick" style:transform={`translate(${tick.x}px, ${tick.y}px) rotate(${tick.a}deg)`}><line y1="-5" y2="5" /></g>
    {/if}
  </svg>
  <p class="ends t-data"><span>0</span><span class="who">{name}</span><span>100</span></p>
</div>

<style>
  .dial { display: grid; justify-items: center; gap: var(--size-1); }
  svg { width: 100%; max-width: 200px; height: auto; overflow: visible; }
  .track { fill: none; stroke: var(--border-subtle); stroke-width: 7; }
  .track.thin { stroke-width: 3; }
  .score { fill: none; stroke: var(--fg); stroke-width: 7; stroke-dasharray: var(--len) 100; }
  .chance { fill: none; stroke: var(--fg-muted); stroke-width: 3; stroke-dasharray: var(--len) 100; }
  .tick line { stroke: var(--fg); stroke-width: 2; }
  .tick { transition: scale 200ms var(--ease-studio); }
  .ends { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: var(--size-2); width: 100%; max-width: 220px; margin: 0; font-size: var(--text-micro); color: var(--fg-muted); }
  .who { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: center; font-family: var(--font-sans); font-size: var(--text-label); color: var(--fg); }
  @media (hover: hover) { :global(.pop:hover) .tick { scale: 1.6; } }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="wait"]) .score, :global([data-reveal="wait"]) .chance { stroke-dasharray: 0 100; }
    :global([data-reveal="in"]) .score { animation: rs-dial-draw 900ms 220ms var(--ease-studio) backwards; }
    :global([data-reveal="in"]) .chance { animation: rs-dial-draw 900ms 380ms var(--ease-studio) backwards; }
  }
  @keyframes -global-rs-dial-draw { from { stroke-dasharray: 0 100; } }
</style>
