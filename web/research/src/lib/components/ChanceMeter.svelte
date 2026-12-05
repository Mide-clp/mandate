<!--
  ChanceMeter: the research's confidence, "Confidence low (30%)", as ten cells, the nearest tenth filled in ink. The filled cells ink in one after another, 30 ms apart, when the meter mounts. A missing
  confidence shows ten empty cells and "No confidence given yet". Reduced motion: filled at once.
  Props: p (0 to 1 or null).
-->
<script lang="ts">
  import Termed from './Termed.svelte';
  let { p }: { p: number | null } = $props();
  const n = $derived(p === null ? 0 : p < 0.05 ? 0 : p >= 0.95 ? 10 : Math.round(p * 10));
  const words = $derived(p === null ? 'No confidence given yet' : `Confidence ${p < 0.45 ? 'low' : p < 0.7 ? 'medium' : 'high'} (${Math.round(Math.max(0, Math.min(1, p)) * 100)}%)`);
</script>

<div class="meter" data-component="ChanceMeter">
  <span class="cells" aria-hidden="true">{#each Array.from({ length: 10 }, (_, i) => i) as i (i)}<i class:on={i < n} style:--i={i}></i>{/each}</span>
  <span class="t-secondary words"><Termed text={words} /></span>
</div>

<style>
  .meter { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-1) var(--size-3); }
  .cells { display: inline-flex; gap: 3px; }
  i { width: 10px; height: 10px; border: 1px solid var(--border); }
  i.on { background: var(--fg); border-color: var(--fg); }
  .words { color: var(--fg-muted); white-space: nowrap; }
  @media (prefers-reduced-motion: no-preference) { i.on { animation: cell-in 160ms calc(200ms + var(--i) * 30ms) var(--ease-enter) both; } }
  @keyframes -global-cell-in { from { opacity: 0; scale: 0.4; } }
</style>
