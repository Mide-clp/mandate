<!--
  ConditionTable: a thesis's conditions with their figures. Each row says the condition in
  its own sentence, then Now, Rule, At lock, Gap and State, with a gauge (ConditionGauge) that shows where the reading
  sits against its rule. The figures are the core's `reading`, read as sent; a row without one
  shows its sentence and state only, and a reading not kept at lock says "not recorded", never a guess.
  Rows go worst first. Broken and at risk rows always show; intact ones past `open` fold under "n more, all intact".
  Every figure is the core's own words (reading.words, core/internal/figures, the same words the book's Figures
  block shows); this table only lays them out and never formats a number. A faulty condition (migration 0046) says
  why and is not counted; with `ondrop` it offers Drop it from the lock, which the page asks about first.
  Desk: a grid table. Phone: each row stacks (sentence and state, then the four figures in two columns, then the gauge).
  Props: rows (ConditionRow[]), atWord ("At lock" for a position thesis, "When written" for a research thesis),
  open (rows shown before the fold, default 4), caption (accessible name), ondrop (row => void, faulty rows only).
  Hooks: [data-component="ConditionTable"], [data-cond={id}], [data-state], [data-cell={now|rule|lock|gap}], [data-more].
-->
<script lang="ts">
  import Glyph from '#lib/components/Glyph.svelte';
  import ConditionGauge from './ConditionGauge.svelte';
  import Button from '#lib/components/Button.svelte';
  import { who } from '#lib/mandate/me.svelte';
  import { byUrgency, STATE_WORD, SEVERITY_WORD, type ConditionRow } from './words';

  let { rows, atWord = 'At lock', open = 4, caption = 'Conditions', ondrop }: { rows: ConditionRow[]; atWord?: string; open?: number; caption?: string; ondrop?: (r: ConditionRow) => void } = $props();

  const ordered = $derived(byUrgency(rows));
  let all = $state(false);
  const urgent = $derived(ordered.filter((r) => r.state === 'broken' || r.state === 'at_risk').length);
  const shown = $derived(all ? ordered : ordered.slice(0, Math.max(open, urgent)));
  const folded = $derived(ordered.length - shown.length);
  const foldedWord = $derived.by(() => {
    const rest = ordered.slice(shown.length);
    return rest.every((r) => r.state === 'intact') ? 'all intact' : rest.every((r) => r.state === 'intact' || r.state === 'unchecked') ? (who.admin ? 'intact or not checked yet' : 'intact or first check tonight') : 'see each';
  });
  const first = (r: ConditionRow) => r.state === 'unchecked' && !who.admin;
  const stateWord = (r: ConditionRow) => (first(r) ? 'First check tonight' : STATE_WORD[r.state]);

  // the core's words, as sent; the column head already says "at lock", so the cell drops the repeat
  const now = (r: ConditionRow) => r.reading?.words.latest || (r.reading?.verdict ?? '') || 'No reading yet';
  const rule = (r: ConditionRow) => r.reading?.words.rule || 'not known';
  const lock = (r: ConditionRow) => (r.reading ? r.reading.words.at_lock.replace(/\s+(at lock|when written)$/, '') || 'not recorded' : 'not known');
  const gap = (r: ConditionRow) => r.reading?.words.gap || 'not known';
  const meta = (r: ConditionRow) => [SEVERITY_WORD[r.severity] ?? r.severity, r.cadence, r.reading?.words.streak || null, r.reading?.words.measures || null].filter(Boolean).join(' · ');
  const glyph = { broken: 'octagon-alert', at_risk: 'triangle-alert', intact: 'check', cannot: 'circle-help', unchecked: 'clock', faulty: 'circle-x' } as const;
</script>

<div class="ct" data-component="ConditionTable">
  <div class="tbl" role="table" aria-label={caption}>
  <div class="head t-micro" role="row">
    <span role="columnheader">Condition</span><span role="columnheader">Now</span><span role="columnheader">Rule</span>
    <span role="columnheader">{atWord}</span><span role="columnheader">Gap</span><span role="columnheader">State</span>
  </div>
  {#each shown as r, i (r.id)}
    <div class="row" role="row" data-cond={r.id} data-state={r.state} style:--i={i}>
      <div class="claim" role="cell">
        <p class="t-body sentence">{r.claim}</p>
        <p class="t-caption meta">{meta(r)}</p>
        {#if r.state === 'faulty'}
          <p class="t-caption faulty" data-faulty>Faulty condition, not counted{r.faultyReason ? `: ${r.faultyReason.replace(/\.$/, '')}` : ''}.</p>
          {#if ondrop && who.admin}<div><Button size="sm" variant="neutral" onclick={() => ondrop?.(r)}>Drop it from the lock</Button></div>{/if}
        {/if}
      </div>
      <span class="fig t-data" role="cell" data-cell="now"><span class="k t-micro" aria-hidden="true">Now</span>{now(r)}</span>
      <span class="fig t-data" role="cell" data-cell="rule"><span class="k t-micro" aria-hidden="true">Rule</span>{rule(r)}</span>
      <span class="fig t-data" role="cell" data-cell="lock"><span class="k t-micro" aria-hidden="true">{atWord}</span><span class:muted={lock(r) === 'not recorded'}>{lock(r)}</span></span>
      <span class="fig t-data gap" role="cell" data-cell="gap" data-dir={r.reading?.gap_pct == null ? 'flat' : r.reading.gap_pct < 0 ? 'down' : 'up'} data-state={r.state}><span class="k t-micro" aria-hidden="true">Gap</span>{gap(r)}</span>
      <span class="state" role="cell">
        <span class="lz t-label" data-tone={r.state}><Glyph name={glyph[r.state]} size={16} />{stateWord(r)}</span>
        {#if r.stateLine && r.stateLine !== STATE_WORD[r.state] && !first(r)}<span class="t-caption sl">{r.stateLine.replace(/^(Intact|At risk|Broken)[,:]?\s*/i, '')}</span>{/if}
      </span>
      {#if r.reading && r.reading.threshold !== null && r.reading.last_value !== null}
        <div class="gauge" role="cell"><ConditionGauge reading={r.reading} op={r.op} cond={r.state} label={r.reading.words.line || `${r.claim}: ${now(r)}, ${rule(r)}, ${gap(r)}.`} /></div>
      {/if}
    </div>
  {/each}
  </div>
  {#if folded > 0 || all}
    <div class="more">
      <button type="button" class="link t-secondary" data-more aria-expanded={all} onclick={() => (all = !all)}>
        {all ? 'Show fewer' : `${folded} more, ${foldedWord}`}<Glyph name={all ? 'chevron-up' : 'chevron-down'} size={16} />
      </button>
    </div>
  {/if}
</div>

<style>
  .ct, .tbl { display: grid; min-width: 0; }
  .head { display: none; color: var(--fg-muted); text-transform: uppercase; letter-spacing: var(--tracking-label); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--size-2) var(--size-4); padding: var(--size-4) 0; border-top: 1px solid var(--border-subtle); }
  .claim { grid-column: 1 / -1; display: grid; gap: var(--size-1); min-width: 0; }
  .sentence { margin: 0; text-wrap: pretty; }
  .meta { margin: 0; color: var(--fg-muted); }
  .faulty { margin: 0; color: var(--fg-warning-strong); text-wrap: pretty; }
  .fig { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; white-space: normal; }
  .k { color: var(--fg-muted); text-transform: uppercase; letter-spacing: var(--tracking-label); }
  .muted { color: var(--fg-muted); }
  .gap[data-state="broken"] { color: var(--fg-danger); }
  .gap[data-state="at_risk"] { color: var(--fg-warning-strong); }
  .state { grid-column: 1 / -1; display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); grid-row: 2; }
  .sl { color: var(--fg-muted); }
  .gauge { grid-column: 1 / -1; min-width: 0; }
  .lz { display: inline-flex; align-items: center; gap: var(--size-1); color: var(--fg); }
  .lz[data-tone="broken"] { color: var(--fg-danger-strong); }
  .lz[data-tone="at_risk"] { color: var(--fg-warning-strong); }
  .lz[data-tone="intact"] { color: var(--fg-success-strong); }
  .lz[data-tone="cannot"], .lz[data-tone="unchecked"], .lz[data-tone="faulty"] { color: var(--fg-muted); }
  .row[data-state="broken"] { box-shadow: inset 2px 0 0 var(--fg-danger); padding-left: var(--size-3); }
  .row[data-state="at_risk"] { box-shadow: inset 2px 0 0 var(--fg-warning); padding-left: var(--size-3); }
  .more { padding: var(--size-3) 0 0; border-top: 1px solid var(--border-subtle); }
  .more button { display: inline-flex; align-items: center; gap: var(--size-1); min-height: var(--size-8); color: var(--fg); cursor: pointer; }
  @media (width >= 1024px) {
    .head, .row { grid-template-columns: minmax(0, 2.1fr) minmax(0, 1.1fr) minmax(0, 1.1fr) minmax(0, 0.9fr) minmax(0, 1.1fr) minmax(0, 1fr); gap: var(--size-2) var(--size-4); align-items: start; }
    .head { display: grid; padding: 0 0 var(--size-2); }
    .claim { grid-column: 1; }
    .state { grid-column: 6; grid-row: 1; flex-direction: column; align-items: flex-start; }
    .k { display: none; }
    .gauge { grid-column: 2 / 6; grid-row: 2; }
  }
</style>
