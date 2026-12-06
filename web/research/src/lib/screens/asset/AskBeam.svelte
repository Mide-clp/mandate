<!--
  AskBeam: one asset's bull and bear case as a balance beam about today's price (Ask Mandate). The pivot is today's
  stored price; the green arm runs right to the bull price, the red arm left to the bear price, each arm's length its
  move from today (the longer move fills its half) and its thickness its probability, so a likely case reads heavy.
  Under it the three figures: the bear price, its move and chance; today; the bull price, its move and chance. The
  ratio line itself is the worker's, worked out in code; the beam only draws the same figures.
  Motion: play() swings both arms out from the pivot (scaleX from 0, 640 ms, the arms 80 ms apart) and lifts the
  figures in after them; nothing moves under reduced motion or the Motion setting, and the beam is drawn whole until
  play is called.
  Props: now (today's price or null), bull, bear ({ price, probability, timeframe }), label (the asset, for the
  accessible sentence).
  Hooks: [data-component="AskBeam"], [data-arm="bull"|"bear"], [data-fig].
-->
<script lang="ts">
  import { motion } from '#lib/motion.svelte';
  import { who } from '#lib/mandate/me.svelte';
  import { money, signedPct } from './words';

  type Side = { price: number; probability: number; timeframe: string };
  let { now, bull, bear, label }: { now: number | null; bull: Side; bear: Side; label: string } = $props();

  const up = $derived(now ? ((bull.price - now) / now) * 100 : null);
  const down = $derived(now ? ((bear.price - now) / now) * 100 : null);
  const span = $derived(Math.max(Math.abs(up ?? 0), Math.abs(down ?? 0), 1));
  const upW = $derived(up !== null && up > 0 ? Math.max(4, (up / span) * 100) : 0);
  const downW = $derived(down !== null && down < 0 ? Math.max(4, (-down / span) * 100) : 0);
  const thick = (p: number) => `${Math.round(4 + Math.min(1, Math.max(0, p)) * 14)}px`;
  const pct = (p: number) => `${Math.round(p * 100)}%`;
  const said = $derived(`${label}: bear ${money(bear.price)}${down !== null ? ` (${signedPct(down, 0)})` : ''} at ${pct(bear.probability)}, today ${now ? money(now) : who.admin ? 'no stored price' : 'no price yet'}, bull ${money(bull.price)}${up !== null ? ` (${signedPct(up, 0)})` : ''} at ${pct(bull.probability)}, over ${bull.timeframe}.`);

  let root = $state<HTMLElement>();
  const EASE = 'cubic-bezier(0.22, 1, 0.36, 1)';
  /** Swing the arms out and lift the figures in; the caller decides when (a fresh answer, or first sight). */
  export function play(delay = 0) {
    if (motion.reduced || !root || typeof root.animate !== 'function') return;
    root.querySelectorAll<HTMLElement>('[data-arm]').forEach((el, i) => {
      el.animate([{ transform: 'scaleX(0)' }, { transform: 'scaleX(1.04)', offset: 0.8 }, { transform: 'scaleX(1)' }],
        { duration: 640, delay: delay + 120 + i * 80, easing: EASE, fill: 'backwards' });
    });
    root.querySelectorAll<HTMLElement>('[data-fig]').forEach((el, i) => {
      el.animate([{ opacity: 0, transform: 'translateY(8px)' }, { opacity: 1, transform: 'none' }],
        { duration: 420, delay: delay + 420 + i * 70, easing: EASE, fill: 'backwards' });
    });
    root.querySelectorAll<HTMLElement>('[data-pivot]').forEach((el) => {
      el.animate([{ transform: 'scale(0.4)', opacity: 0 }, { transform: 'scale(1)', opacity: 1 }], { duration: 260, delay, easing: EASE, fill: 'backwards' });
    });
  }
</script>

<figure class="beam" data-component="AskBeam" bind:this={root}>
  <div class="track" role="img" aria-label={said}>
    <div class="half down"><span class="arm" data-arm="bear" style:width={`${downW}%`} style:height={thick(bear.probability)}></span></div>
    <span class="pivot" data-pivot aria-hidden="true"></span>
    <div class="half up"><span class="arm" data-arm="bull" style:width={`${upW}%`} style:height={thick(bull.probability)}></span></div>
  </div>
  <figcaption class="figs">
    <span class="fig bear" data-fig="bear"><span class="t-micro k">Bear</span><span class="t-data v">{money(bear.price)}</span>
      <span class="t-caption m">{down !== null ? signedPct(down, 0) : 'not known'} · {pct(bear.probability)}</span></span>
    <span class="fig now" data-fig="now"><span class="t-micro k">Today</span><span class="t-data v">{now ? money(now) : 'not known'}</span>
      <span class="t-caption m">{bull.timeframe}</span></span>
    <span class="fig bull" data-fig="bull"><span class="t-micro k">Bull</span><span class="t-data v">{money(bull.price)}</span>
      <span class="t-caption m">{up !== null ? signedPct(up, 0) : 'not known'} · {pct(bull.probability)}</span></span>
  </figcaption>
</figure>

<style>
  .beam { display: grid; gap: var(--size-2); margin: 0; min-width: 0; }
  .track { display: grid; grid-template-columns: minmax(0, 1fr) 12px minmax(0, 1fr); align-items: center; height: var(--size-8); border-bottom: 1px solid var(--border-subtle); }
  .half { display: flex; align-items: center; height: 100%; min-width: 0; overflow: clip; }
  .down { justify-content: flex-end; }
  .arm { display: block; border-radius: var(--radius-pill); }
  .down .arm { background: var(--fg-danger); transform-origin: right center; }
  .up .arm { background: var(--fg-success); transform-origin: left center; }
  .pivot { justify-self: center; width: 12px; height: 12px; border-radius: var(--radius-pill); border: 2px solid var(--fg); background: var(--bg-app); }
  .figs { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-2); }
  .fig { display: grid; gap: 2px; min-width: 0; }
  .now { justify-items: center; text-align: center; }
  .bull { justify-items: end; text-align: right; }
  .k { color: var(--fg-muted); }
  .bear .v, .bear .m { color: var(--fg-danger); }
  .bull .v, .bull .m { color: var(--fg-success); }
  .m { overflow-wrap: anywhere; }
</style>
