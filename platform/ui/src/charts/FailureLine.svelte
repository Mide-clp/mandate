<!--
  FailureLine: the System status stage, one failure cause big: the count as the display figure, the sentence, the
  time span, and a 24 hour line with one tick per failure (newest at the right), the last tick breathing while the
  screen is still. Props: g (the failure group), now (ms).
Shared by platform/ui (decision D23): a plain group (count, sentence, first, last, times, subjects) instead of the research API type.
-->
<script lang="ts">
  import { clockTime as hhmm, day } from './words';
  type FailureGroup = { count: number; sentence: string; first: string; last: string; times?: string[]; subjects: string[] };
  const clockOrDate = (iso: string, now: number) => {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return 'n/a';
    return d.toISOString().slice(0, 10) === new Date(now).toISOString().slice(0, 10) ? hhmm(d.getTime()) : `${day(d.getTime(), now)} ${hhmm(d.getTime())}`;
  };
  let { g, now }: { g: FailureGroup; now: number } = $props();
  const start = $derived(now - 86_400_000);
  const ticks = $derived((g.times ?? [g.last]).map((t) => Date.parse(t)).filter((t) => t >= start).map((t) => ((t - start) / 86_400_000) * 100));
  const hours = $derived([0, 6, 12, 18, 24].map((h) => ({ x: (h / 24) * 100, t: hhmm(start + h * 3_600_000) })));
</script>

<div class="fl" data-component="FailureLine">
  <p class="big"><span class="fig">{g.count}</span><span class="sent">{g.sentence}.</span></p>
  <p class="t-secondary span">{g.first === g.last ? clockOrDate(g.last, now) : `${clockOrDate(g.first, now)} to ${clockOrDate(g.last, now)}`} UTC{#if g.subjects.length} · {g.subjects.slice(0, 3).join(', ')}{/if}</p>
  <div class="line" aria-hidden="true">
    <span class="rule"></span>
    {#each ticks as x, i (i)}<span class="tk" class:last={i === 0} style:left={`${x}%`}></span>{/each}
    {#each hours as h (h.x)}<span class="hl" class:first={h.x === 0} class:end={h.x === 100} style:left={`${h.x}%`}>{h.t}</span>{/each}
  </div>
</div>

<style>
  .fl { display: grid; gap: var(--size-3); min-height: 260px; padding: var(--size-5) var(--size-5) var(--size-8); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); align-content: start; }
  p { margin: 0; }
  .big { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--size-5); align-items: start; }
  .fig { font-family: var(--font-figure); font-variant-numeric: var(--figure-numeric); font-size: var(--text-display); line-height: var(--text-display-lh); font-weight: 500; letter-spacing: var(--tracking-display); color: var(--fg-danger); }
  .sent { font-size: var(--text-h1); line-height: var(--text-h1-lh); font-weight: 500; letter-spacing: var(--tracking-h1); padding-top: 6px; text-wrap: pretty; }
  .span { color: var(--fg-muted); }
  .line { position: relative; height: 44px; margin-top: var(--size-4); }
  .rule { position: absolute; left: 0; right: 0; top: 14px; height: 1px; background: var(--border-strong); }
  .tk { position: absolute; top: 4px; width: 2px; height: 20px; margin-left: -1px; background: var(--fg-danger); }
  .tk.last { width: 3px; }
  @media (prefers-reduced-motion: no-preference) { :global([data-stage][data-idle]) .tk.last { animation: dot-pulse var(--motion-loop) ease-in-out infinite alternate; } }
  .hl { position: absolute; top: 28px; translate: -50% 0; font-family: var(--font-micro); font-variant-numeric: var(--figure-numeric); font-size: var(--text-micro); line-height: var(--text-micro-lh); color: var(--fg-muted); }
  .hl.first { translate: 0 0; }
  .hl.end { translate: -100% 0; }
  @media (width < 1024px) { .big { grid-template-columns: minmax(0, 1fr); gap: var(--size-2); } .fig { font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); } .sent { font-size: var(--text-h2); line-height: var(--text-h2-lh); } }
</style>
