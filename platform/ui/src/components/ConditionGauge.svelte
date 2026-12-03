<!--
  ConditionGauge: one condition's rule as a short scale (the asset page redesign, the condition row). The shaded,
  hatched zone is where the rule fails; the hairline tick is the bar itself; the hollow ring is the reading at lock and
  the ink dot the reading now. When the gauge first scrolls into view the dot slides from the reading at lock to the
  reading now (520 ms, ease.studio) and a broken rule's zone pulses once; under reduced motion it is drawn at rest.
  Without a reading at lock the dot simply lands. The ticks say rule, lock and now; the figures themselves sit in
  the row beside it, in the core's words. A reading with no number (a soft condition, an event) draws nothing.
  Shared by platform/ui (decision D23): Meme Desk's InvalidationTrack draws each invalidation with it.
  Props: reading ({ threshold, last_value, value_at_lock }), op (lt, lte, gt, gte), cond (CondState), label (accessible sentence).
  Hooks: [data-component="ConditionGauge"], [data-gauge-zone], [data-gauge-lock], [data-gauge-now], [data-moved].
-->
<script lang="ts" module>
  /** Readings as numbers: the rule's threshold, the reading when the position or thesis was locked, and now. */
  export type GaugeReading = { threshold: number | null; last_value: number | null; value_at_lock: number | null };
  export type CondState = 'intact' | 'at_risk' | 'broken' | 'cannot' | 'unchecked' | 'faulty';
</script>

<script lang="ts">
  import { motion } from '../motion/motion.svelte';
  import { onFirstSight } from '../motion/seen';
  const failsBelow = (op: string) => op === 'lt' || op === 'lte';
  const failsAbove = (op: string) => op === 'gt' || op === 'gte';

  let { reading, op, cond, label }: { reading: GaugeReading; op: string; cond: CondState; label: string } = $props();

  const geo = $derived.by(() => {
    const t = reading.threshold, now = reading.last_value, lock = reading.value_at_lock;
    if (t === null || now === null || !(failsBelow(op) || failsAbove(op))) return null;
    const vs = [t, now, ...(lock !== null ? [lock] : [])];
    let lo = Math.min(...vs), hi = Math.max(...vs);
    const span = hi - lo || Math.abs(hi) * 0.2 || 1;
    lo -= span * 0.35; hi += span * 0.35;
    const x = (v: number) => ((v - lo) / (hi - lo)) * 100;
    return { t: x(t), now: x(now), lock: lock === null ? null : x(lock), below: failsBelow(op) };
  });

  let dot = $state<HTMLElement>();
  let zone = $state<HTMLElement>();
  let moved = $state(false);
  function play(node: HTMLElement) {
    if (motion.reduced || typeof IntersectionObserver === 'undefined') { moved = true; return; }
    return onFirstSight(node, (how) => {
      moved = true;
      const g = geo;
      if (how === 'jump' || !g || !dot) return;
      const from = g.lock ?? g.now;
      const w = node.getBoundingClientRect().width;
      dot.animate([{ transform: `translateX(${((from - g.now) / 100) * w}px)`, opacity: g.lock === null ? 0 : 1 }, { transform: 'translateX(0)', opacity: 1 }],
        { duration: 520, delay: 120, easing: 'cubic-bezier(0.22, 1, 0.36, 1)', fill: 'backwards' });
      if (cond === 'broken' && zone) zone.animate([{ opacity: 1 }, { opacity: 0.35 }, { opacity: 1 }], { duration: 640, delay: 560, easing: 'ease-in-out' });
    });
  }
</script>

{#if geo}
  <div class="gauge" data-component="ConditionGauge" data-state={cond} data-moved={moved ? 'true' : undefined} role="img" aria-label={label} {@attach play}>
    <div class="track">
      <span bind:this={zone} class="zone" data-gauge-zone style:left={geo.below ? '0%' : `${geo.t}%`} style:right={geo.below ? `${100 - geo.t}%` : '0%'}></span>
      <span class="bar" style:left={`${geo.t}%`}></span>
      {#if geo.lock !== null}<span class="lock" data-gauge-lock style:left={`${geo.lock}%`}></span>{/if}
      <span bind:this={dot} class="now" data-gauge-now style:left={`${geo.now}%`}></span>
    </div>
    <div class="ticks t-micro" aria-hidden="true">
      <span class="tk rule" style:left={`${geo.t}%`}>rule</span>
      {#if geo.lock !== null && Math.abs(geo.lock - geo.now) > 14 && Math.abs(geo.lock - geo.t) > 14}<span class="tk" style:left={`${geo.lock}%`}>lock</span>{/if}
      {#if Math.abs(geo.now - geo.t) > 14}<span class="tk nowlab" style:left={`${geo.now}%`}>now</span>{/if}
    </div>
  </div>
{/if}

<style>
  .gauge { display: grid; gap: 2px; min-width: 0; }
  .track { position: relative; height: 14px; }
  .track::before { content: ""; position: absolute; left: 0; right: 0; top: 50%; height: 1px; background: var(--border-strong); opacity: 0.5; }
  .zone { position: absolute; top: 2px; bottom: 2px; background: repeating-linear-gradient(135deg, var(--fg-muted) 0 1px, transparent 1px 4px); opacity: 0.55; border-radius: var(--radius-hair); }
  .gauge[data-state="broken"] .zone { background: repeating-linear-gradient(135deg, var(--fg-danger) 0 1px, transparent 1px 4px); opacity: 0.8; }
  .gauge[data-state="at_risk"] .zone { background: repeating-linear-gradient(135deg, var(--fg-warning) 0 1px, transparent 1px 4px); opacity: 0.8; }
  .bar { position: absolute; top: 0; bottom: 0; width: 2px; margin-left: -1px; background: var(--fg); }
  .lock { position: absolute; top: 50%; width: 9px; height: 9px; margin: -4.5px 0 0 -4.5px; border-radius: var(--radius-pill); border: 1.5px solid var(--fg-muted); background: var(--bg-app); }
  .now { position: absolute; top: 50%; width: 10px; height: 10px; margin: -5px 0 0 -5px; border-radius: var(--radius-pill); background: var(--fg); box-shadow: 0 0 0 2px var(--bg-app); }
  .gauge[data-state="broken"] .now { background: var(--fg-danger); }
  .gauge[data-state="at_risk"] .now { background: var(--fg-warning); }
  .ticks { position: relative; height: var(--text-micro-lh); color: var(--fg-muted); }
  .tk { position: absolute; translate: -50% 0; white-space: nowrap; }
  .tk.rule { color: var(--fg); }
  .tk:first-child:not(:only-child) { z-index: 1; }
</style>
