<!--
  SpendChart: the Money stage's plot, spend by UTC day with the budget line (console-charts day bar form, drawn in
  HTML so every mark is a DOM node and the entrance runs on the compositor). One bar per UTC day from the server's day
  totals; a day with no charges is a gap, a day whose charges all lack a price is an outlined stub. Four hairlines, y
  labels in mono, x labels spaced for the window, today named. The budget is a dashed rule at its height; when it sits
  far above the busiest day the rule pins to the top and says so, so the bars stay readable.
  The day cursor (interaction-feel: the stage you scrub): hovering a day or pressing Left and Right moves it, and it
  stays where it was left; the detail panel beside the plot reads it. Home and End jump; Enter or a click selects the
  day, which narrows the AI sessions table. One tab stop for the whole plot (each day is too narrow to be a target).
  Idle life: after 1.8 s untouched the cursor band breathes slowly; any input stops it; none under reduced motion.
  Draws once per mount: bars rise left to right and the budget rule traces in; refetches swap geometry instantly.
  Props: days (oldest first), budget (8-digit string or null), cursor (bindable day), selected (bindable day or
  null), height (plot px), oninteract (first touch, for the stage hint).
Shared by platform/ui (decision D23): plain numbers (cost per day, budget) with a money formatter and day words as props; the detail id and the
  budget words are props. Meme Desk's cost per review and AI spend per day use it.
  Props also: fmt, dayShort, dayLong, budgetWord, detailId, label, today (YYYY-MM-DD, default today in UTC).
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { motion } from '../motion/motion.svelte';
  import { dollars, shortDay, day as dayWord } from './words';

  type Day = { day: string; cost: number | string | null; calls: number; runs?: number; unpriced?: number };
  let { days, budget, cursor = $bindable(null), selected = $bindable(null), height = 168, oninteract, fmt = (n: number) => dollars(n), dayShort = (d: string) => shortDay(d), dayLong = (d: string) => dayWord(d),
    budgetWord = 'Budget', detailId, label, today = new Date().toISOString().slice(0, 10) }: {
    days: Day[]; budget: number | string | null; cursor?: string | null; selected?: string | null; height?: number; oninteract?: () => void;
    fmt?: (n: number) => string; dayShort?: (d: string) => string; dayLong?: (d: string) => string; budgetWord?: string; detailId?: string; label?: string; today?: string;
  } = $props();
  const short = (d: string) => dayShort(d);
  const long = (d: string) => dayLong(d);
  const formatUsd = (v: number | string | null) => (v === null ? 'n/a' : fmt(Number(v)));
  const num = (s: number | string | null) => (s === null ? 0 : Number(s));
  /** niceStep (charts skill): round up to 1, 2, 2.5 or 5 times a power of ten. */
  function niceStep(x: number): number {
    if (!(x > 0)) return 1;
    const p = 10 ** Math.floor(Math.log10(x));
    for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= x) return m * p;
    return 10 * p;
  }
  const maxDay = $derived(Math.max(0, ...days.map((d) => num(d.cost))));
  const cap = $derived(budget === null ? null : Number(budget));
  /** The budget joins the scale only when it is within four times the busiest day; otherwise it pins to the top. */
  const capOnScale = $derived(cap !== null && (maxDay === 0 ? false : cap <= maxDay * 4));
  const step = $derived(niceStep((capOnScale ? Math.max(maxDay, cap!) : maxDay) / 3));
  const top = $derived(step * 3);
  const pct = (v: number) => Math.max(0, Math.min(100, (v / top) * 100));
  const gridVals = $derived([3, 2, 1, 0].map((i) => i * step));
  const total = $derived(days.reduce((n, d) => n + (d.cost === null ? 0 : 1), 0));
  const every = $derived(days.length <= 7 ? 1 : days.length <= 14 ? 2 : 5);
  const cursorDay = $derived(days.find((d) => d.day === cursor) ?? null);

  let idle = $state(false);
  let idleTimer: ReturnType<typeof setTimeout> | null = null;
  function touch() {
    idle = false;
    if (idleTimer) clearTimeout(idleTimer);
    if (!motion.reduced) idleTimer = setTimeout(() => (idle = true), 1800);
    oninteract?.();
  }

  let plot = $state<HTMLElement | null>(null);
  let drawn = $state<'false' | 'drawing' | 'true'>('false');
  onMount(() => {
    if (!idleTimer && !motion.reduced) idleTimer = setTimeout(() => (idle = true), 1800);
    if (!plot) { drawn = 'true'; return; }
    const bars = [...plot.querySelectorAll<HTMLElement>('[data-bar]')];
    const rule = plot.querySelector<HTMLElement>('[data-cap-rule]');
    const anims: Animation[] = [];
    const ease = 'cubic-bezier(.22, 1, .36, 1)';
    if (motion.reduced) {
      anims.push(plot.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 200, easing: 'ease-out' }));
    } else {
      bars.forEach((b, i) => anims.push(b.animate([{ transform: 'scaleY(0)' }, { transform: 'scaleY(1)' }], { duration: 260, delay: i * (days.length <= 7 ? 40 : 14), easing: ease, fill: 'backwards' })));
      if (rule) anims.push(rule.animate([{ transform: 'scaleX(0)' }, { transform: 'scaleX(1)' }], { duration: 600, delay: 80, easing: ease, fill: 'backwards' }));
    }
    drawn = 'drawing';
    const finish = () => { for (const a of anims) { try { a.finish(); } catch { /* already done */ } } };
    const stop = () => { finish(); window.removeEventListener('pointerdown', stop, true); window.removeEventListener('keydown', stop, true); };
    window.addEventListener('pointerdown', stop, true);
    window.addEventListener('keydown', stop, true);
    Promise.all(anims.map((a) => a.finished.catch(() => undefined))).then(() => { for (const a of anims) a.cancel(); drawn = 'true'; stop(); });
    return () => { stop(); if (idleTimer) clearTimeout(idleTimer); };
  });

  function pick(d: Day) { touch(); selected = selected === d.day ? null : d.day; }
  function keys(e: KeyboardEvent) {
    const i = Math.max(0, days.findIndex((d) => d.day === cursor));
    const to = e.key === 'ArrowLeft' ? i - 1 : e.key === 'ArrowRight' ? i + 1 : e.key === 'Home' ? 0 : e.key === 'End' ? days.length - 1 : null;
    if (to !== null) { e.preventDefault(); touch(); cursor = days[Math.max(0, Math.min(days.length - 1, to))].day; return; }
    if ((e.key === 'Enter' || e.key === ' ') && cursorDay) { e.preventDefault(); pick(cursorDay); }
  }
</script>

<div class="chart" data-chart="spend-by-day" data-drawn={drawn} data-idle={idle ? 'true' : undefined} data-component="SpendChart" style:--plot-h="{height}px">
  <div class="yaxis" aria-hidden="true">
    {#each gridVals as v (v)}<span class="t-data y" style:bottom="{pct(v)}%">{formatUsd(v)}</span>{/each}
  </div>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div class="plot" bind:this={plot} role="group" tabindex="0" aria-roledescription="chart"
    aria-label={label ?? `Spend by day, ${days.length} UTC days, ${total} with spend. Left and Right move the day; Enter picks it.`}
    aria-describedby={detailId} onkeydown={keys} onpointerdown={touch}>
    {#each gridVals as v (v)}<i class="grid" style:bottom="{pct(v)}%"></i>{/each}
    {#if cap !== null}
      <div class="cap" class:pinned={!capOnScale} style:bottom={capOnScale ? `${pct(cap)}%` : '100%'} aria-hidden="true">
        <i data-cap-rule></i>
        <span class="t-caption cap-label">{capOnScale ? `${budgetWord} ${formatUsd(budget)}` : `${budgetWord} ${formatUsd(budget)} a day, above this scale`}</span>
      </div>
    {/if}
    <div class="days" style:grid-template-columns="repeat({days.length}, minmax(0, 1fr))">
      {#each days as d (d.day)}
        {@const v = num(d.cost)}
        <!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
        <div class="day" data-day={d.day} data-selected={selected === d.day ? 'true' : undefined} data-today={d.day === today ? 'true' : undefined}
          data-active={cursor === d.day ? 'true' : undefined} onmouseenter={() => { touch(); cursor = d.day; }} onclick={() => pick(d)}>
          {#if d.cost !== null && v > 0}
            <span class="bar" data-bar data-value={String(d.cost)} style:height="{Math.max(pct(v), 1.5)}%"></span>
          {:else if d.calls > 0}
            <span class="bar stub" data-bar data-value="unpriced"></span>
          {/if}
        </div>
      {/each}
    </div>
    {#if cursorDay}<span class="sr-only" aria-live="polite">{long(cursorDay.day)}, {cursorDay.cost === null ? 'no spend' : formatUsd(cursorDay.cost)}</span>{/if}
  </div>
  <div class="xaxis" aria-hidden="true" style:grid-template-columns="repeat({days.length}, minmax(0, 1fr))">
    {#each days as d, i (d.day)}
      {@const back = days.length - 1 - i}
      <span class="t-caption x" class:now={d.day === today} class:on={d.day === cursor}>{d.day === today ? 'Today' : back % every === 0 && back >= every ? short(d.day) : ''}</span>
    {/each}
  </div>
</div>

<style>
  .chart { display: grid; grid-template-columns: 56px minmax(0, 1fr); grid-template-rows: var(--plot-h) 24px; column-gap: var(--size-2); padding-top: var(--size-6); }
  .yaxis { position: relative; grid-row: 1; }
  .y { position: absolute; right: 0; translate: 0 50%; color: var(--fg-muted); font-family: var(--font-figure); font-size: var(--text-label); font-variant-numeric: var(--figure-numeric); }
  .plot { position: relative; grid-row: 1; grid-column: 2; outline: none; }
  .plot:focus-visible { outline: 2px solid var(--ring); outline-offset: 4px; border-radius: var(--radius-md); }
  .grid { position: absolute; left: 0; right: 0; height: 1px; background: var(--border-subtle); }
  .days { position: absolute; inset: 0; display: grid; }
  .day { position: relative; height: 100%; cursor: pointer; }
  .day::before { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0; pointer-events: none; }
  .day[data-active="true"]::before { opacity: var(--layer-hover); }
  .day[data-active="true"]::after { content: ""; position: absolute; top: 0; bottom: 0; left: 50%; width: 1px; background: var(--fg); opacity: 0.35; pointer-events: none; }
  .plot:focus-visible .day[data-active="true"]::before { opacity: var(--layer-focus); }
  .day[data-selected="true"]::before { background: var(--chart-5); opacity: var(--layer-selected); }
  .bar { position: absolute; bottom: 0; left: 20%; width: 60%; background: var(--fg); transform-origin: bottom; }
  .day[data-active="true"] .bar, .day[data-selected="true"] .bar { background: var(--chart-5); }
  .bar.stub { height: var(--size-1); background: none; border: 1px dashed var(--fg); }
  .cap { position: absolute; left: 0; right: 0; height: 0; z-index: 1; pointer-events: none; }
  .cap i { position: absolute; left: 0; right: 0; top: 0; border-top: 1px dashed var(--chart-3); transform-origin: left; }
  .cap-label { position: absolute; right: 0; bottom: 4px; padding-left: var(--size-2); color: var(--fg-danger); background: var(--bg-app); white-space: nowrap; }
  .cap.pinned .cap-label { bottom: 6px; }
  .xaxis { grid-row: 2; grid-column: 2; display: grid; align-items: end; }
  .x { color: var(--fg-muted); white-space: nowrap; overflow: visible; text-align: center; justify-self: center; }
  .x.now { color: var(--fg); font-weight: 500; }
  .x.on { color: var(--fg); }
  @media (prefers-reduced-motion: no-preference) {
    .chart[data-idle="true"] .day[data-active="true"]::before { animation-name: money-breathe; animation-duration: 2400ms; animation-timing-function: ease-in-out; animation-iteration-count: infinite; animation-direction: alternate; }
  }
  @keyframes -global-money-breathe { from { opacity: 0.04; } to { opacity: 0.14; } }
  @media (width < 1024px) { .chart { grid-template-columns: 44px minmax(0, 1fr); } }
</style>
