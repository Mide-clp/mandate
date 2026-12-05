<!--
  SpendGauge: today's AI spend against the daily budget as a half dial, and the last 14 days as small columns. The
  dial sweeps to its value and the columns grow left to right the first time the card scrolls into view. A day over
  the budget is drawn in the danger colour and named in the text, never by colour alone (the card line says it).
  Shared by platform/ui (decision D23): it marks itself for its first-sight sweep, prints its figures beside the
  dial (fmt, "of", the budget), and can mark steps on the dial (Meme Desk's budget steps at 90, 97 and 100 percent),
  each a tick with its percent in words in the accessible sentence.
  Props: spent (today), budget (a day), days (per day, oldest first), fmt (money words), steps (fractions of the
  budget to mark), label (accessible sentence), showFigure (print "2.71 of 4.00" under the dial, default true).
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  import { dollars } from './words';
  let { spent, budget, days, fmt = (n: number) => dollars(n), steps = [], label, showFigure = true }: {
    spent: number; budget: number; days: number[]; fmt?: (n: number) => string; steps?: number[]; label?: string; showFigure?: boolean;
  } = $props();
  const overDays = $derived(budget > 0 ? days.filter((d) => d > budget).length : 0);
  const sentence = $derived(label ?? `${fmt(spent)} spent of ${fmt(budget)} today, ${Math.round((budget > 0 ? spent / budget : 0) * 100)} percent${steps.length ? `; steps at ${steps.map((s) => `${Math.round(s * 100)}`).join(', ')} percent` : ''}. Last ${days.length} days${overDays ? `, ${overDays} over budget` : ', none over budget'}.`);
  const share = $derived(budget > 0 ? Math.max(0, Math.min(1, spent / budget)) : 0);
  /** Columns scale to the busiest day, so small spending still has a shape; the budget line shows only when a day
   * came near it. */
  const peak = $derived(Math.max(...days, 0.0001));
  const max = $derived(budget > 0 && budget <= peak * 1.5 ? Math.max(budget, peak) : peak);
  const tip = $derived.by(() => { const a = Math.PI * (1 - share); return { x: 50 + 40 * Math.cos(a), y: 50 - 40 * Math.sin(a) }; });
</script>

<div class="gauge" data-component="SpendGauge" role="img" aria-label={sentence} {@attach reveal(0)}>
  <div class="dialbox">
  <svg class="dial" viewBox="0 0 100 56" role="presentation" focusable="false">
    <path class="track" d="M10 50 A40 40 0 0 1 90 50" />
    <path class="val" d="M10 50 A40 40 0 0 1 90 50" pathLength="1" style:--v={share} />
    <circle class="tip" cx={tip.x} cy={tip.y} r="3" />
    {#each [0, 0.25, 0.5, 0.75, 1] as t (t)}
      {@const a = Math.PI * (1 - t)}
      <line class="tick" x1={50 + 45 * Math.cos(a)} y1={50 - 45 * Math.sin(a)} x2={50 + 48 * Math.cos(a)} y2={50 - 48 * Math.sin(a)} />
    {/each}
    {#each steps as t (t)}
      {@const a = Math.PI * (1 - Math.min(1, t))}
      <line class="step" class:reached={share >= t} data-step={t} x1={50 + 33 * Math.cos(a)} y1={50 - 33 * Math.sin(a)} x2={50 + 49 * Math.cos(a)} y2={50 - 49 * Math.sin(a)} />
    {/each}
  </svg>
  {#if showFigure}<p class="fig t-data"><b>{fmt(spent)}</b> of {fmt(budget)}</p>{/if}
  </div>
  <div class="cols">
    {#each days as d, i (i)}
      <i class:over={budget > 0 && d > budget} style:--h={Math.max(0.04, d / max)} style:--d={`${i * 30}ms`}></i>
    {/each}
    {#if budget > 0 && budget <= max}<b class="cap" style:bottom={`${(budget / max) * 100}%`}></b>{/if}
  </div>
</div>

<style>
  .gauge { display: grid; grid-template-columns: 120px minmax(0, 1fr); align-items: center; gap: var(--size-4); }
  .dial { width: 120px; height: 67px; overflow: visible; }
  .track { fill: none; stroke: var(--border-subtle); stroke-width: 6; stroke-linecap: round; }
  .val { fill: none; stroke: var(--fg); stroke-width: 6; stroke-linecap: round; stroke-dasharray: var(--v) 1; }
  .tip { fill: var(--bg-app); stroke: var(--fg); stroke-width: 1.5; }
  .tick { stroke: var(--fg-muted); stroke-width: 0.8; }
  .step { stroke: var(--fg-warning); stroke-width: 1.4; stroke-dasharray: 2 1.5; }
  .step.reached { stroke-dasharray: none; }
  .dialbox { display: grid; gap: var(--size-1); justify-items: center; }
  .fig { margin: 0; color: var(--fg-muted); font-size: var(--text-micro); }
  .fig b { color: var(--fg); font-weight: 500; }
  .cols { position: relative; height: 56px; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); align-items: end; gap: 3px; border-bottom: 1px solid var(--border); }
  .cols i { height: calc(var(--h) * 100%); background: var(--fg); transform-origin: bottom; }
  .cols i:last-of-type { background: var(--fg); box-shadow: 0 0 0 1px var(--bg-app), 0 0 0 2px var(--fg); }
  .cols i.over { background: var(--fg-danger); }
  .cap { position: absolute; left: 0; right: 0; border-top: 1px dashed var(--fg-muted); }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="wait"]) .val { stroke-dasharray: 0 1; }
    :global([data-reveal="in"]) .val { animation: gauge-sweep 900ms 150ms var(--ease-studio) both; }
    :global([data-reveal="wait"]) .cols i { scale: 1 0; }
    :global([data-reveal="in"]) .cols i { animation: col-grow 420ms calc(300ms + var(--d)) var(--ease-studio) both; }
  }
  @keyframes -global-gauge-sweep { from { stroke-dasharray: 0 1; } }
  @keyframes -global-col-grow { from { scale: 1 0; } }
</style>
