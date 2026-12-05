<!--
  Figures: what one thesis condition compared (operator, 18 Oct 2026: "for when thesis breaks, we don't see the data
  compared, for instance pump thesis just broke, but I don't know by what figures it does"). Under a condition's claim:
  what it measures in the registry's plain words ("Measures: total value locked", so a revenue claim measured by total
  value locked shows the mismatch), then the rule, the latest reading and when it was read, the reading at lock, the
  gap to the bar and the streak, each as the core words it (core/internal/figures). A soft condition shows the judge's
  verdict and its reason. A faulty condition (migration 0046) leads with why it is faulty; its row says "Faulty
  condition, not counted".
  Every word comes from the core; nothing here formats or parses a number.
  Compact: one line (latest, rule, gap) for a tight row.
  Props: reading, faulty (the reason a condition is faulty), compact.
  Hooks: [data-component="Figures"][data-kind], [data-fig="measures|rule|latest|at-lock|gap|streak|verdict|reason"],
  [data-fig-faulty].
-->
<script lang="ts">
  import type { Reading } from '#lib/screens/portfolio/trade';

  let { reading, faulty = '', compact = false }: { reading: Reading; faulty?: string; compact?: boolean } = $props();
  const w = $derived(reading.words);
  const soft = $derived(reading.kind === 'soft');
  const rows = $derived(
    soft
      ? [
          { k: 'verdict', label: 'Latest', v: w.latest || 'Not judged yet' },
          { k: 'streak', label: 'Streak', v: w.streak },
          { k: 'reason', label: 'Why', v: reading.reason ?? '' },
        ]
      : [
          { k: 'rule', label: 'Rule', v: w.rule },
          { k: 'latest', label: 'Latest', v: w.latest || 'No reading yet' },
          { k: 'at-lock', label: 'Was', v: w.at_lock },
          { k: 'gap', label: 'Gap', v: w.gap },
          { k: 'streak', label: 'Streak', v: w.streak },
        ],
  );
  const line = $derived([w.latest, w.rule, w.gap].filter(Boolean).join(' · '));
</script>

<div class="fig" class:compact data-component="Figures" data-kind={reading.kind}>
  {#if faulty}
    <p class="faulty t-caption" data-fig-faulty><b>Why it is faulty:</b> {faulty.replace(/\.$/, '')}.</p>
  {/if}
  <p class="measures t-caption" data-fig="measures">{w.measures}</p>
  {#if compact}
    {#if line}<p class="one t-caption t-data">{line}</p>{/if}
  {:else}
    <dl class="rows t-caption">
      {#each rows.filter((r) => r.v) as r (r.k)}
        <div class="row" data-fig={r.k}><dt>{r.label}</dt><dd class="t-data">{r.v}</dd></div>
      {/each}
    </dl>
  {/if}
</div>

<style>
  .fig { display: grid; gap: 2px; min-width: 0; }
  p { margin: 0; }
  .measures { color: var(--fg-muted); }
  .faulty { color: var(--fg-warning-strong); text-wrap: pretty; }
  .faulty b { font-weight: 500; }
  .rows { margin: 0; display: grid; gap: 1px; }
  .row { display: grid; grid-template-columns: 7ch minmax(0, 1fr); gap: var(--size-2); align-items: baseline; }
  dt { color: var(--fg-muted); }
  dd { margin: 0; color: var(--fg); overflow-wrap: anywhere; }
  .one { color: var(--fg); overflow-wrap: anywhere; }
</style>
