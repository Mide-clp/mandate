<!--
  SessionDots: the last 30 UTC days as a dot matrix, one column per day and one dot per AI session (scaled so the
  busiest day is at most six dots high; the scale is named under the plot when a dot stands for more than one).
  The dots drop into place column by column the first time the card scrolls into view, and today's column lifts
  when the card is hovered. The first and last day are labelled in words.
  Props: runs (AI sessions per day, oldest first).
Shared by platform/ui (decision D23): it marks itself for its first-sight drop; the words are props.
  Props also: fromWord, toWord, unitWord, label.
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  let { runs, fromWord = `${runs.length} days ago`, toWord = 'today', unitWord = 'sessions', label }: { runs: number[]; fromWord?: string; toWord?: string; unitWord?: string; label?: string } = $props();
  const peak = $derived(Math.max(0, ...runs));
  const per = $derived(Math.max(1, Math.ceil(peak / 6)));
  const cols = $derived(runs.map((r) => (r > 0 ? Math.max(1, Math.round(r / per)) : 0)));
</script>

<div class="dots" data-component="SessionDots" {@attach reveal(0)}>
  <div class="grid" role="img" aria-label={label ?? `${runs.reduce((a, b) => a + b, 0)} ${unitWord} over ${runs.length} days, ${runs.at(-1) ?? 0} ${toWord}`}>
    {#each cols as n, i (i)}
      <span class="col" class:today={i === cols.length - 1} style:--c={i}>
        {#each { length: n } as _, k (k)}<i style:--k={k}></i>{/each}
        {#if n === 0}<b></b>{/if}
      </span>
    {/each}
  </div>
  <div class="ends t-data"><span>{fromWord}</span>{#if per > 1}<span>one dot is {per} {unitWord}</span>{/if}<span>{toWord}</span></div>
</div>

<style>
  .dots { display: grid; gap: 6px; }
  .grid { height: 64px; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: 2px; align-items: end; border-bottom: 1px solid var(--border); padding-bottom: 3px; }
  .col { display: flex; flex-direction: column-reverse; align-items: center; gap: 2px; min-width: 0; }
  .col i { width: 100%; max-width: 8px; aspect-ratio: 1; border-radius: var(--radius-pill); background: var(--fg); }
  .col b { width: 2px; height: 2px; border-radius: var(--radius-pill); background: var(--border); }
  .col.today i { background: var(--chart-5); }
  .ends { display: flex; justify-content: space-between; gap: var(--size-2); color: var(--fg-muted); font-size: var(--text-micro); }
  @media (prefers-reduced-motion: no-preference) {
    .col { transition: translate 200ms var(--ease-studio); }
    :global(.pop:hover) .col.today { translate: 0 -4px; }
    :global([data-reveal="wait"]) .col i { opacity: 0; }
    :global([data-reveal="in"]) .col i { animation: money-dot-drop 360ms calc(240ms + var(--c) * 18ms + var(--k) * 40ms) var(--ease-spring) both; }
  }
  @keyframes -global-money-dot-drop { from { opacity: 0; translate: 0 -14px; scale: 0.4; } }
</style>
