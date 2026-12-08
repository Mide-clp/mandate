<!--
  DayStrip: the stage of the Activity log. It has one bar for each hour (or for each six hours over a week).
  The height of a bar is the lines written. The inked base is the failures.
  Click a bar, or use Left and Right on the strip, to select it.
  The selected bar has an outline and a tick below it. The tick pulses while the screen does not change (idle life).
  Hour labels show every few bars. The bars grow one time on first view.
  Props: bins ({ start, end, n, failed }[]), selected (bindable index), label (the accessible name), unitWord (what
  the bar counts), failWord (its inked base), height (px).
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  import { clockTime as hhmm } from './words';
  let { bins, selected = $bindable(0), label, unitWord = 'lines', failWord = 'failed', height = 220 }: {
    bins: { start: number; end: number; n: number; failed: number }[]; selected?: number; label: string; unitWord?: string; failWord?: string; height?: number;
  } = $props();
  const max = $derived(Math.max(1, ...bins.map((b) => b.n)));
  const every = $derived(bins.length > 24 ? 4 : 3);
  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowRight') { e.preventDefault(); selected = Math.min(bins.length - 1, selected + 1); }
    else if (e.key === 'ArrowLeft') { e.preventDefault(); selected = Math.max(0, selected - 1); }
    else if (e.key === 'Home') { e.preventDefault(); selected = 0; }
    else if (e.key === 'End') { e.preventDefault(); selected = bins.length - 1; }
  }
  function pick(e: MouseEvent) { const b = (e.target as HTMLElement).closest<HTMLElement>('[data-bin]'); if (b) selected = Number(b.dataset.bin); }
  const day = (t: number) => new Date(t).toUTCString().slice(0, 3);
</script>

<div class="strip" role="slider" tabindex="0" aria-label={label} aria-valuemin={0} aria-valuemax={bins.length - 1} aria-valuenow={selected}
  aria-valuetext={bins[selected] ? `${hhmm(bins[selected].start)} to ${hhmm(bins[selected].end)}, ${bins[selected].n} ${unitWord}, ${bins[selected].failed} ${failWord}` : ''} onkeydown={key} onclick={pick} data-component="DayStrip" {@attach reveal(0)}>
  <div class="bars" style:--cols={bins.length} style:--h={`${height}px`}>
    {#each bins as b, i (b.start)}
      <span class="bar" data-bin={i} data-on={i === selected ? '' : undefined} style:--i={i}>
        <span class="col" style:height={`${Math.max(b.n ? 6 : 2, (b.n / max) * 100)}%`}>
          {#if b.failed}<span class="fail" style:height={`${(b.failed / Math.max(1, b.n)) * 100}%`}></span>{/if}
        </span>
        {#if i === selected}<span class="tick"></span>{/if}
      </span>
    {/each}
  </div>
  <div class="axis" style:--cols={bins.length} aria-hidden="true">
    {#each bins as b, i (b.start)}<span class="lab">{#if i % every === 0}{bins.length > 24 ? `${day(b.start)} ${hhmm(b.start)}` : hhmm(b.start)}{/if}</span>{/each}
  </div>
</div>

<style>
  .strip { display: grid; gap: var(--size-2); padding: var(--size-4); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-app); outline-offset: 2px; }
  .bars { display: grid; grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); gap: 3px; height: var(--h, 220px); align-items: end; }
  .bar { position: relative; height: 100%; display: flex; align-items: flex-end; border-radius: var(--radius-xs); }
  .bar::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: var(--fg); opacity: 0; pointer-events: none; }
  @media (hover: hover) { .bar:hover::after { opacity: var(--layer-hover); } }
  .col { position: relative; width: 100%; background: var(--border); border-radius: var(--radius-xs) var(--radius-xs) 0 0; display: flex; align-items: flex-end; overflow: hidden; }
  .fail { width: 100%; background: color-mix(in oklch, var(--fg-danger) 55%, var(--bg-app)); }
  .bar[data-on] .col { background: var(--fg); }
  .bar[data-on] .fail { background: var(--fg-danger); box-shadow: inset 0 2px 0 var(--bg-app); }
  .tick { position: absolute; left: 50%; bottom: -10px; width: 6px; height: 6px; margin-left: -3px; border-radius: var(--radius-pill); background: var(--fg); }
  @media (prefers-reduced-motion: no-preference) { :global([data-stage][data-idle]) .tick { animation: dot-pulse var(--motion-loop) ease-in-out infinite alternate; } }
  .axis { display: grid; grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); gap: 3px; margin-top: var(--size-2); }
  .lab { font-family: var(--font-micro); font-variant-numeric: var(--figure-numeric); font-size: var(--text-micro); line-height: var(--text-micro-lh); color: var(--fg-muted); white-space: nowrap; overflow: visible; }
  @media (width < 1024px) { .bars { height: min(var(--h, 220px), 160px); gap: 2px; } .axis { gap: 2px; } }
  .col { transform-origin: bottom; }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="in"]) .col { animation: col-grow 420ms calc(120ms + var(--i) * 18ms) var(--ease-studio) both; }
  }
  @keyframes -global-col-grow { from { scale: 1 0; } }
</style>
