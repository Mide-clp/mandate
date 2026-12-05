<!--
  ScoreSpread: how the evidence scores are spread (Research desk card "Typical score"). Every scored asset is one dot,
  stacked in columns by score band from 0 on the left to the strongest band on the right, so a tall column is where
  most assets sit. A dashed line marks the median and is labelled. The dots drop into their columns one band at a
  time the first time the card rises into view.
  Props: scores (numbers), median (number or null), bands (how many columns, default 10).
-->
<script lang="ts">
  let { scores, median, bands = 10 }: { scores: number[]; median: number | null; bands?: number } = $props();
  const top = $derived(Math.max(10, Math.ceil(Math.max(0, ...scores) / 10) * 10));
  const cols = $derived.by(() => {
    const c = Array.from({ length: bands }, () => 0);
    for (const s of scores) c[Math.min(bands - 1, Math.floor((s / top) * bands))]++;
    return c;
  });
  const at = $derived(median === null ? null : Math.min(100, (median / top) * 100));
</script>

<div class="spread" data-component="ScoreSpread">
  <div class="cols" style:--b={bands}>
    {#each cols as n, i (i)}
      <!-- At most six dots per band; a taller band prints its count on top. -->
      <span class="col" style:--d={`${i * 50}ms`}>
        {#each Array.from({ length: Math.min(6, n) }) as _, k (k)}<b style:--k={k}></b>{/each}
        {#if n > 6}<em class="t-data">{n}</em>{/if}
      </span>
    {/each}
    {#if at !== null}<span class="med" style:left={`${at}%`}><span class="t-data">median {median}</span></span>{/if}
  </div>
  <div class="ends t-data"><span>0</span><span>{top}</span></div>
</div>

<style>
  .spread { display: grid; gap: 6px; }
  .cols { position: relative; height: 72px; display: grid; grid-template-columns: repeat(var(--b), minmax(0, 1fr)); align-items: end; border-bottom: 1px solid var(--border); }
  .col { display: flex; flex-direction: column-reverse; align-items: center; gap: 2px; padding-bottom: 3px; }
  .col b { width: 8px; height: 8px; border-radius: var(--radius-pill); background: var(--fg); }
  .col em { font-style: normal; font-size: var(--text-micro); color: var(--fg-muted); }
  .med { position: absolute; top: 0; bottom: 0; width: 0; border-left: 1px dashed var(--fg-muted); }
  .med span { position: absolute; top: -2px; left: 4px; white-space: nowrap; font-size: var(--text-micro); color: var(--fg-muted); }
  .ends { display: flex; justify-content: space-between; color: var(--fg-muted); font-size: var(--text-micro); }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="wait"]) .col b { opacity: 0; }
    :global([data-reveal="in"]) .col b { animation: rs-drop 360ms calc(220ms + var(--d) + var(--k) * 30ms) var(--ease-spring) backwards; }
  }
  @keyframes -global-rs-drop { from { opacity: 0; translate: 0 -18px; } }
</style>
