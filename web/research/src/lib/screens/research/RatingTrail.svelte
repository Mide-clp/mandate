<!--
  RatingTrail: the latest ratings as stems on a time line (Research desk card "Latest ratings"). Oldest on the left,
  newest on the right; each stem's height is that rating's evidence score against the strongest one shown, and a
  head sits on top: filled when the call is 5 in 10 or better, a ring when it is weaker or there is no call. Ratings
  from today are drawn in ink, older ones muted. The stems grow from the line one after another the first time the
  card rises into view, and on hover of the card the newest one lifts.
  Props: items ({ id, score, chance, today }[], newest first).
-->
<script lang="ts">
  let { items }: { items: { id: string; score: number | null; chance: number | null; today: boolean }[] } = $props();
  const shown = $derived([...items].slice(0, 14).reverse());
  const top = $derived(Math.max(1, ...shown.map((r) => r.score ?? 0)));
</script>

<div class="trail" data-component="RatingTrail">
  <div class="stems">
    {#each shown as r, i (r.id)}
      <span class="stem" class:today={r.today} style:--d={`${i * 40}ms`}>
        <i style:--h={Math.max(0.08, (r.score ?? 0) / top)}><b class:sure={(r.chance ?? 0) >= 0.5}></b></i>
      </span>
    {/each}
  </div>
  <div class="ends t-data"><span>older</span><span>newest</span></div>
</div>

<style>
  .trail { display: grid; gap: 6px; }
  .stems { height: 72px; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); align-items: end; border-bottom: 1px solid var(--border); }
  .stem { display: flex; justify-content: center; align-items: end; height: 100%; }
  .stem i { position: relative; width: 2px; height: calc(var(--h) * 60px); background: var(--fg-muted); transform-origin: bottom; }
  .stem.today i { background: var(--fg); }
  .stem b { position: absolute; left: 50%; top: 0; width: 8px; height: 8px; translate: -50% -50%; border-radius: var(--radius-pill); background: var(--bg-app); box-shadow: inset 0 0 0 1.5px var(--fg); }
  .stem b.sure { background: var(--fg); }
  .stem:last-child i { transition: translate 200ms var(--ease-studio); }
  .ends { display: flex; justify-content: space-between; color: var(--fg-muted); font-size: var(--text-micro); }
  @media (hover: hover) { :global(.pop:hover) .stem:last-child i { translate: 0 -6px; } }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="wait"]) .stem i { scale: 1 0; }
    :global([data-reveal="in"]) .stem i { animation: rs-stem 420ms calc(240ms + var(--d)) var(--ease-studio) backwards; }
  }
  @keyframes -global-rs-stem { from { scale: 1 0; } }
</style>
