<!--
  CauseBars: what went wrong, by cause (Activity desk card "Failures"). The top four plain causes as bars against the
  largest, the count in mono at the end, the cause in words above. The bars run out from the left one after another
  the first time the card rises into view. With nothing failed, one quiet line says so.
  Props: groups ({ cause, count }[]), window (the span the counts cover, for the empty line).
-->
<script lang="ts">
  let { groups, window }: { groups: { cause: string; count: number }[]; window: string } = $props();
  const top = $derived([...groups].sort((a, b) => b.count - a.count).slice(0, 4));
  const max = $derived(Math.max(1, ...top.map((g) => g.count)));
</script>

<div class="bars" data-component="CauseBars">
  {#each top as g, i (g.cause + i)}
    <div class="bar" style:--d={`${i * 80}ms`}>
      <span class="c t-caption">{g.cause}</span>
      <span class="track"><i style:--w={g.count / max}></i></span>
      <span class="n t-data">{g.count}</span>
    </div>
  {:else}
    <p class="t-caption none">Nothing failed in the {window}.</p>
  {/each}
</div>

<style>
  .bars { display: grid; gap: var(--size-2); }
  .bar { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-2); align-items: center; }
  .c { grid-column: 1 / -1; color: var(--fg-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .track { height: 6px; }
  .track i { display: block; height: 100%; width: calc(var(--w) * 100%); min-width: 3px; border-radius: var(--radius-pill); background: var(--fg-danger); transform-origin: left; transition: scale 200ms var(--ease-studio); }
  .n { font-size: var(--text-label); }
  .none { margin: 0; color: var(--fg-muted); }
  @media (hover: hover) { :global(.pop:hover) .bar:first-child .track i { scale: 1 1.6; } }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="wait"]) .track i { scale: 0 1; }
    :global([data-reveal="in"]) .track i { animation: ac-bar-grow 520ms calc(240ms + var(--d)) var(--ease-studio) backwards; }
  }
  @keyframes -global-ac-bar-grow { from { scale: 0 1; } }
</style>
