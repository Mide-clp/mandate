<!--
  ValueScale: the value axis of a report, the second axis next to the evidence score (ScoreArc).
  It shows how attractive the price is, not how well the case is researched.
  It shows the value figure from 0 to 100 (50 is a fair price).
  It shows a scale of five directions, from strongly overvalued to strongly undervalued.
  The step of the report is filled and named.
  One line gives the gap to fair value, its range and the confidence word.
  An unrated valuation draws no range and says so.
  The filled step inks in one time on mount. Reduced motion: it draws at once.
  Props: value ({ score, word, band, gap_pct?, low_pct?, high_pct? } or null: renders nothing), compact (the figure
  and the word only, for the Home case next to the evidence arc).
-->
<script lang="ts" module>
  export type ValueAxis = { score: number; word: string; band: string; gap_pct?: number | null; low_pct?: number | null; high_pct?: number | null };
  /** Scale order, from left to right. */
  export const WORDS = ['strongly overvalued', 'overvalued', 'neutral', 'undervalued', 'strongly undervalued'] as const;
  const pct = (x: number) => `${x > 0 ? '+' : ''}${Math.round(x)}%`;
  /** The one line below the scale: the gap, the range if there is one, and the confidence word. */
  export function valueLine(v: ValueAxis): string {
    const gap = v.gap_pct ?? null;
    const head = gap === null || Math.round(gap) === 0 ? 'Fair value about the price' : `Fair value ${pct(gap)} against the price`;
    if (v.band === 'unrated' || v.low_pct == null || v.high_pct == null) return `${head}; too unsure to draw a range (unrated).`;
    return `${head}, range ${pct(v.low_pct)} to ${pct(v.high_pct)}; ${v.band}.`;
  }
</script>

<script lang="ts">
  let { value, compact = false }: { value: ValueAxis | null | undefined; compact?: boolean } = $props();
  const on = $derived(value ? WORDS.indexOf(value.word as (typeof WORDS)[number]) : -1);
  const word = $derived(value ? value.word[0].toUpperCase() + value.word.slice(1) : '');
</script>

{#if value}
  <figure class="vs" class:compact data-component="ValueScale">
    <p class="fig"><span class="n">{Math.round(value.score)}</span><span class="of">/100</span> <span class="w">value</span></p>
    <p class="word">{word}</p>
    {#if !compact}
      <ol class="steps" aria-label="Direction, from strongly overvalued to strongly undervalued">
        {#each WORDS as w, i (w)}
          <li class:on={i === on} aria-current={i === on ? 'true' : undefined}><span class="sr">{w}</span></li>
        {/each}
      </ol>
      <figcaption class="t-secondary line">{valueLine(value)}</figcaption>
    {/if}
  </figure>
{/if}

<style>
  .vs { margin: 0; display: grid; gap: var(--size-1); min-width: 0; }
  .fig { margin: 0; display: flex; align-items: baseline; gap: 1px; }
  .n { font-family: var(--font-figure); font-variant-numeric: var(--figure-numeric); font-size: var(--text-h1); line-height: var(--text-h1-lh); font-weight: 500; font-feature-settings: "calt" 0; }
  .of { font-family: var(--font-figure); font-size: var(--text-micro); color: var(--fg-muted); }
  .w { margin-left: var(--size-1); font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--label-tracking); text-transform: var(--label-case); color: var(--fg-muted); }
  .word { margin: 0; font-size: var(--text-body); line-height: var(--text-body-lh); font-weight: 500; }
  .steps { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(5, 1fr); gap: 3px; max-width: 240px; }
  .steps li { height: 8px; border: 1px solid var(--border); }
  .steps li.on { background: var(--fg); border-color: var(--fg); }
  .line { margin: 0; color: var(--fg-muted); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .compact .n { font-size: var(--text-h2); line-height: var(--text-h2-lh); }
  @media (prefers-reduced-motion: no-preference) { .steps li.on { animation: vs-step-in 240ms 200ms var(--ease-enter) both; } }
  @keyframes -global-vs-step-in { from { opacity: 0; scale: 0.6; } }
</style>
