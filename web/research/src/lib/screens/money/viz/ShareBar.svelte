<!--
  ShareBar: where the money went as one bar split by share, the biggest first. Each part has its own texture (solid,
  hatched, outlined, dotted), never colour alone, and its name and share are printed under it. The parts grow in
  from the left one after another the first time the card scrolls into view and part slightly on hover, like
  pages fanned apart.
  Props: parts ({ label, value }[], any order; at most four are drawn, the rest join "Other").
-->
<script lang="ts">
  let { parts }: { parts: { label: string; value: number }[] } = $props();
  const shown = $derived.by(() => {
    const s = [...parts].filter((p) => p.value > 0).sort((a, b) => b.value - a.value);
    const head = s.slice(0, 3);
    const rest = s.slice(3).reduce((n, p) => n + p.value, 0);
    return rest > 0 ? [...head, { label: 'Other', value: rest }] : head;
  });
  const total = $derived(shown.reduce((n, p) => n + p.value, 0));
  const pctOf = (v: number) => (total > 0 ? Math.round((v / total) * 100) : 0);
</script>

<div class="share" data-component="ShareBar">
  {#if total > 0}
    <div class="bar">
      {#each shown as p, i (p.label)}<i class={`p${i}`} style:flex-grow={total > 0 ? (p.value / total) * 100 : 0} style:--i={i}></i>{/each}
    </div>
    <ul class="key t-secondary">
      {#each shown as p, i (p.label)}<li><b class={`sw p${i}`}></b><span class="name">{p.label}</span><span class="t-data">{pctOf(p.value)}%</span></li>{/each}
    </ul>
  {:else}
    <div class="bar empty"></div>
  {/if}
</div>

<style>
  .share { display: grid; gap: var(--size-3); }
  .bar { display: flex; gap: 3px; height: 28px; }
  .bar i { flex-basis: 0; min-width: 6px; transform-origin: left; }
  .bar.empty { border: 1px dashed var(--border); }
  .p0 { background: var(--fg); }
  .p1 { background-image: repeating-linear-gradient(135deg, var(--fg) 0 2px, transparent 2px 6px); box-shadow: inset 0 0 0 1px var(--fg); }
  .p2 { box-shadow: inset 0 0 0 1.5px var(--fg); }
  .p3 { background-image: radial-gradient(circle, var(--fg) 1px, transparent 1.5px); background-size: 5px 5px; box-shadow: inset 0 0 0 1px var(--fg); }
  .key { margin: 0; padding: 0; list-style: none; display: grid; gap: 2px; }
  .key li { display: grid; grid-template-columns: 12px minmax(0, 1fr) auto; align-items: center; gap: var(--size-2); }
  .sw { width: 12px; height: 12px; }
  .name { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  @media (prefers-reduced-motion: no-preference) {
    .bar i { transition: translate 200ms var(--ease-studio); }
    :global(.pop:hover) .bar i:nth-child(2) { translate: 3px 0; }
    :global(.pop:hover) .bar i:nth-child(3) { translate: 6px 0; }
    :global(.pop:hover) .bar i:nth-child(4) { translate: 9px 0; }
    :global([data-reveal="wait"]) .bar i { scale: 0 1; }
    :global([data-reveal="in"]) .bar i { animation: money-share-grow 520ms calc(220ms + var(--i) * 120ms) var(--ease-studio) both; }
  }
  @keyframes -global-money-share-grow { from { scale: 0 1; } }
</style>
