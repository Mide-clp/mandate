<!--
  Days14: the last 14 UTC days of work as columns. Each column is the AI sessions of that day.
  A ring is on top of each day that produced a rating. The ring is filled when there were two or more.
  The first time the card scrolls into view, the columns grow from left to right. It marks itself for this.
  On hover of the card, the column for today is underlined. The first and last day have labels in words.
  Props: sessions (for each day, oldest first), ratings (for each day, oldest first), fromWord, toWord, label
  (the accessible sentence).
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  let { sessions, ratings = [], fromWord = `${sessions.length} days ago`, toWord = 'today', label }: { sessions: number[]; ratings?: number[]; fromWord?: string; toWord?: string; label?: string } = $props();
  const max = $derived(Math.max(1, ...sessions));
</script>

<div class="days" data-component="Days14" {@attach reveal(0)} role="img" aria-label={label ?? `${sessions.reduce((a, b) => a + b, 0)} over ${sessions.length} days, ${sessions.at(-1) ?? 0} ${toWord}`}>
  <div class="cols">
    {#each sessions as s, i (i)}
      <span class="col" style:--d={`${i * 30}ms`}>
        {#if (ratings[i] ?? 0) > 0}<b class="r" class:many={(ratings[i] ?? 0) > 1}></b>{/if}
        <i style:--h={s > 0 ? Math.max(0.06, s / max) : 0.02}></i>
      </span>
    {/each}
  </div>
  <div class="ends t-data"><span>{fromWord}</span><span>{toWord}</span></div>
</div>

<style>
  .days { display: grid; gap: 6px; }
  .cols { height: 64px; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: 3px; border-bottom: 1px solid var(--border); }
  .col { display: flex; flex-direction: column; justify-content: end; align-items: center; gap: 3px; min-width: 0; }
  .col i { width: 100%; height: calc(var(--h) * 52px); background: var(--fg); transform-origin: bottom; }
  .col:last-child i { background: var(--fg); }
  .r { width: 6px; height: 6px; border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1.5px var(--fg); }
  .r.many { background: var(--fg); }
  .ends { display: flex; justify-content: space-between; color: var(--fg-muted); font-size: var(--text-micro); }
  @media (hover: hover) { :global(.pop:hover) .col:last-child { box-shadow: 0 2px 0 var(--fg); } }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="wait"]) .col i { scale: 1 0; }
    :global([data-reveal="in"]) .col i { animation: col-grow 420ms calc(250ms + var(--d)) var(--ease-studio) both; }
  }
  @keyframes -global-col-grow { from { scale: 1 0; } }
</style>
