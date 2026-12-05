<!--
  HoldStack: the practice positions as a small fan of tickets (Research desk card "Holding"). One ticket per asset
  held on paper, its name in mono; up to five are drawn and a sixth says how many more. The tickets deal in from the
  left the first time the card rises into view, and on hover of the card the fan opens wider, like a hand of cards.
  With nothing held, one dashed blank ticket says so.
  Props: names (the assets held).
-->
<script lang="ts">
  let { names }: { names: string[] } = $props();
  const shown = $derived(names.slice(0, 5));
  const more = $derived(Math.max(0, names.length - shown.length));
  const mid = $derived((shown.length - 1) / 2);
</script>

<div class="fan" data-component="HoldStack">
  {#if shown.length}
    {#each shown as n, i (n + i)}
      <span class="tk t-data" style:--o={i - mid} style:--d={`${i * 70}ms`}>{n}</span>
    {/each}
    {#if more}<span class="more t-caption">and {more} more</span>{/if}
  {:else}
    <span class="tk blank t-caption">nothing held</span>
  {/if}
</div>

<style>
  .fan { position: relative; height: 84px; display: flex; justify-content: center; align-items: end; padding-bottom: var(--size-2); }
  .tk { position: relative; display: grid; place-items: center; width: 72px; height: 44px; margin: 0 -10px; padding: 0 var(--size-1); border: 1px solid var(--fg); border-radius: var(--radius-md); background: var(--bg-app); box-shadow: 3px 3px 0 var(--card-shadow); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--text-label);
    transform-origin: 50% 140%; rotate: calc(var(--o) * 7deg); translate: 0 calc(var(--o) * var(--o) * 2px); transition: rotate 260ms var(--ease-studio), translate 260ms var(--ease-studio); }
  .blank { width: 112px; border-style: dashed; color: var(--fg-muted); box-shadow: none; rotate: 0deg; }
  .more { position: absolute; right: 0; bottom: 0; color: var(--fg-muted); }
  @media (hover: hover) { :global(.pop:hover) .tk:not(.blank) { rotate: calc(var(--o) * 13deg); translate: calc(var(--o) * 8px) calc(var(--o) * var(--o) * 3px - 4px); } }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="wait"]) .tk { opacity: 0; }
    :global([data-reveal="in"]) .tk { animation: rs-deal 480ms calc(240ms + var(--d)) var(--ease-spring) backwards; }
  }
  @keyframes -global-rs-deal { from { opacity: 0; rotate: -24deg; translate: -60px 12px; } }
</style>
