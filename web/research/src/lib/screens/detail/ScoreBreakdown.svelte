<!--
  ScoreBreakdown: the evidence score by component (memo heading "Score by component"), largest share first. Each row
  is the component's plain name, its points of its maximum in mono, the share drawn as the score rule, and why in
  plain words (how many claims, how much of what full marks need, how much argues against). The risk penalty closes
  the list as a subtraction, so the rows add up to the printed score. Components with no claim collapse into one line.
  Props: parts (ScoreComponents from the report).
-->
<script lang="ts">
  import { componentWord, plural, scoreText } from './copy';
  import type { ScoreComponents, ScoreComponent } from './api';
  let { parts }: { parts: ScoreComponents } = $props();

  const why = (c: ScoreComponent) => {
    if (!c.rows) return 'No claims yet.';
    const need = Math.round(Math.min(1, c.coverage ?? 0) * 100);
    const against = c.contra ? `, ${scoreText(c.contra)} weight against` : '';
    return `${plural(c.rows, 'claim')}, ${need}% of what full marks need${against}.`;
  };
  const rows = $derived(Object.entries(parts.components ?? {}).sort((a, b) => b[1].points - a[1].points || b[1].max - a[1].max));
  const scored = $derived(rows.filter(([, c]) => c.rows > 0));
  const empty = $derived(rows.filter(([, c]) => !c.rows));
</script>

<ol class="rows" data-rows data-component="ScoreBreakdown">
  {#each scored as [k, c] (k)}
    <li class="row" data-row>
      <span class="name" data-col="name">{componentWord(k)}</span>
      <span class="fig t-data" data-col="figure">{scoreText(c.points)}<span class="muted">{` of ${scoreText(c.max)}`}</span></span>
      <span class="rule" data-col="rule" aria-hidden="true"><i style:scale="{c.max ? Math.min(1, c.points / c.max) : 0} 1"></i></span>
      <span class="why t-secondary" data-col="why">{why(c)}</span>
    </li>
  {/each}
  {#if empty.length}
    <li class="row quiet" data-row>
      <span class="name" data-col="name">No claims yet</span>
      <span class="fig t-data" data-col="figure">0<span class="muted">{` of ${scoreText(empty.reduce((s, [, c]) => s + c.max, 0))}`}</span></span>
      <span class="rule" data-col="rule" aria-hidden="true"><i style:scale="0 1"></i></span>
      <span class="why t-secondary" data-col="why">{empty.map(([k]) => componentWord(k)).join(', ')}.</span>
    </li>
  {/if}
  {#if parts.penalty}
    <li class="row penalty" data-row>
      <span class="name" data-col="name">Risks</span>
      <span class="fig t-data" data-col="figure">-{scoreText(parts.penalty)}</span>
      <span class="rule" data-col="rule" aria-hidden="true"></span>
      <span class="why t-secondary" data-col="why">{plural(parts.risk_rows ?? 0, 'risk claim')}, 5 points off each, at most 30.</span>
    </li>
  {/if}
</ol>

<style>
  .rows { display: grid; margin: 0; }
  .row { display: grid; grid-template-columns: minmax(120px, 160px) 80px 56px minmax(0, 1fr); gap: var(--size-3); align-items: baseline; padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .name { font-weight: 500; }
  .quiet .name { font-weight: 400; color: var(--fg-muted); }
  .fig { text-align: right; }
  .muted, .why { color: var(--fg-muted); }
  .rule { position: relative; width: 48px; height: 2px; align-self: center; }
  .rule::before { content: ""; position: absolute; inset: 0.5px 0; background: var(--border-subtle); }
  .rule i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  .penalty .rule::before { display: none; }
  @media (width < 640px) { .row { grid-template-columns: minmax(0, 1fr) auto; } .rule { display: none; } .why { grid-column: 1 / -1; } }
</style>
