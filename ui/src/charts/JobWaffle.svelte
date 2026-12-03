<!--
  JobWaffle: today's jobs as a grid of small squares (Activity desk card "Today"). One square per job finished since
  00:00 UTC: filled ink for a job that finished, a red ring for one that failed, so the share of failures reads at a
  glance. Past 160 jobs each square stands for more than one and the legend says how many. The squares print in, row
  by row, the first time the card rises into view; on hover of the card the failed ones lift.
  Props: done, failed.
Shared by platform/ui (decision D23): it marks itself for its first-sight print; the words are props (okWord, badWord, unitWord).
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  let { done, failed, okWord = 'finished', badWord = 'failed', unitWord = 'jobs' }: { done: number; failed: number; okWord?: string; badWord?: string; unitWord?: string } = $props();
  const total = $derived(done + failed);
  const per = $derived(Math.max(1, Math.ceil(total / 160)));
  const cells = $derived.by(() => {
    const d = Math.round(done / per), f = Math.round(failed / per);
    return [...Array.from({ length: d }, () => 'ok'), ...Array.from({ length: f }, () => 'bad')];
  });
</script>

<div class="waffle" data-component="JobWaffle" {@attach reveal(0)}>
  <div class="grid" role="img" aria-label={`${done} ${okWord}, ${failed} ${badWord}`}>
    {#each cells as c, i (i)}<b class={c} style:--k={Math.min(i, 160)}></b>{/each}
  </div>
  <p class="key t-caption"><span class="sw ok"></span>{okWord} <span class="sw bad"></span>{badWord}{#if per > 1}<span class="per"> · one square is {per} {unitWord}</span>{/if}</p>
</div>

<style>
  .waffle { display: grid; gap: var(--size-2); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, 8px); gap: 3px; min-height: 30px; }
  b { width: 8px; height: 8px; border-radius: var(--radius-hair); }
  b.ok { background: var(--fg); }
  b.bad { box-shadow: inset 0 0 0 1.5px var(--fg-danger); transition: translate 200ms var(--ease-studio); }
  .key { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-1); margin: 0; color: var(--fg-muted); }
  .sw { display: inline-block; width: 8px; height: 8px; border-radius: var(--radius-hair); margin-left: var(--size-1); }
  .sw:first-child { margin-left: 0; }
  .sw.ok { background: var(--fg); }
  .sw.bad { box-shadow: inset 0 0 0 1.5px var(--fg-danger); }
  @media (hover: hover) { :global(.pop:hover) b.bad { translate: 0 -3px; } }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="wait"]) .grid b { opacity: 0; }
    :global([data-reveal="in"]) .grid b { animation: ac-cell-pop 240ms calc(220ms + var(--k) * 5ms) var(--ease-spring) backwards; }
  }
  @keyframes -global-ac-cell-pop { from { opacity: 0; scale: 0.2; } }
</style>
