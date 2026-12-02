<!--
  ChanceMeter: the research's confidence, "Confidence low (30%)", as ten cells, the nearest tenth filled in ink. The filled cells ink in one after another, 30 ms apart, when the meter mounts. A missing
  confidence shows ten empty cells and "No confidence given yet". Reduced motion: filled at once.
  Shared by platform/ui (decision D23): with words, cells and filled it is any count toward a need, e.g. "needs 30
  graded decisions (has 6)" or a gate check "waiting 3 of 7 days" (cells 7, filled 3).
  Props: p (0 to 1 or null), words (overrides the confidence words), cells (default 10), filled (overrides the cells
  p fills), tone ('warn' | 'danger' for the filled cells).
-->
<script lang="ts">
  import Termed from './Termed.svelte';
  let { p = null, words: wordsIn, cells = 10, filled, tone }: { p?: number | null; words?: string; cells?: number; filled?: number; tone?: 'warn' | 'danger' } = $props();
  const n = $derived(filled !== undefined ? Math.max(0, Math.min(cells, Math.round(filled))) : p === null ? 0 : p < 0.05 ? 0 : p >= 0.95 ? cells : Math.round(p * cells));
  const words = $derived(wordsIn ?? (p === null ? 'No confidence given yet' : `Confidence ${p < 0.45 ? 'low' : p < 0.7 ? 'medium' : 'high'} (${Math.round(Math.max(0, Math.min(1, p)) * 100)}%)`));
</script>

<div class="meter" data-component="ChanceMeter" data-tone={tone}>
  <span class="cells" aria-hidden="true">{#each Array.from({ length: cells }, (_, i) => i) as i (i)}<i class:on={i < n} style:--i={i}></i>{/each}</span>
  <span class="t-secondary words"><Termed text={words} /></span>
</div>

<style>
  .meter { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-1) var(--size-3); }
  .cells { display: inline-flex; flex-wrap: wrap; gap: 3px; max-width: 100%; }
  .meter { min-width: 0; max-width: 100%; }
  i { width: 10px; height: 10px; border: 1px solid var(--border); }
  i.on { background: var(--fg); border-color: var(--fg); }
  .meter[data-tone="warn"] i.on { background: var(--fg-warning); border-color: var(--fg-warning); }
  .meter[data-tone="danger"] i.on { background: var(--fg-danger); border-color: var(--fg-danger); }
  .words { color: var(--fg-muted); white-space: nowrap; }
  @media (prefers-reduced-motion: no-preference) { i.on { animation: cell-in 160ms calc(200ms + var(--i) * 30ms) var(--ease-enter) both; } }
  @keyframes -global-cell-in { from { opacity: 0; scale: 0.4; } }
</style>
