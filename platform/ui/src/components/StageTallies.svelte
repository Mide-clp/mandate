<!--
  StageTallies: the counts of a stage as a small print table, today next to the last 7 days.
  It uses the words of the stage (Safety check: checked, passed, dropped; Verdict: researched, watched, rejected).
  Then it shows what waits there now and what runs.
  When the stage has outcomes, one split bar for the week is below the table.
  The passed share is in ink, the dropped share is hatched, and the remainder (still in progress) is blank.
  The bar fills from the left one time when the page opens. Reduced motion: it shows at once.
  Each figure is also in the table. Thus the bar is not the only place for a number.
  Props: stage (TallyStage: label, today, week, waiting, running, words; null while loading).
  Hooks: [data-component="StageTallies"], [data-tally=<in|passed|dropped|waiting|running>] rows.
-->
<script lang="ts" module>
  export type StageTally = { in: number; passed: number | null; dropped: number | null };
  export type TallyWords = { in: string; passed?: string; dropped?: string; waiting?: string };
  /** The counts of one stage, in its own words. */
  export type TallyStage = { label: string; today: StageTally; week: StageTally; waiting: number | null; running: number; words: TallyWords };
</script>

<script lang="ts">
  import Skeleton from './Skeleton.svelte';
  let { stage }: { stage: TallyStage | null | undefined } = $props();
  const rows = $derived.by(() => {
    if (!stage) return [];
    const w = stage.words;
    const out: { key: string; label: string; today: number | null; week: number | null }[] = [{ key: 'in', label: w.in, today: stage.today.in, week: stage.week.in }];
    if (stage.today.passed !== null && w.passed) out.push({ key: 'passed', label: w.passed, today: stage.today.passed, week: stage.week.passed });
    if (stage.today.dropped !== null && w.dropped) out.push({ key: 'dropped', label: w.dropped, today: stage.today.dropped, week: stage.week.dropped });
    return out;
  });
  const split = $derived.by(() => {
    if (!stage || stage.week.passed === null || stage.week.dropped === null || stage.week.in === 0) return null;
    const total = Math.max(stage.week.in, stage.week.passed + stage.week.dropped);
    return { passed: stage.week.passed / total, dropped: stage.week.dropped / total };
  });
</script>

<div class="tallies" data-component="StageTallies">
  {#if !stage}
    <Skeleton lines={3} />
  {:else}
    <table>
      <caption class="sr-only">{stage.label}: today and the last 7 days</caption>
      <thead><tr><th scope="col"><span class="sr-only">Count</span></th><th scope="col" class="t-label">Today</th><th scope="col" class="t-label">7 days</th></tr></thead>
      <tbody>
        {#each rows as r (r.key)}
          <tr data-tally={r.key}><th scope="row" class="t-secondary">{r.label}</th><td class="t-data">{r.today ?? 'n/a'}</td><td class="t-data">{r.week ?? 'n/a'}</td></tr>
        {/each}
        {#if stage.waiting !== null}
          <tr data-tally="waiting" class="now"><th scope="row" class="t-secondary">{stage.words.waiting ?? 'waiting'} now</th><td class="t-data">{stage.waiting}</td><td class="t-data"></td></tr>
        {/if}
        {#if stage.running > 0}
          <tr data-tally="running" class="now"><th scope="row" class="t-secondary">running now</th><td class="t-data">{stage.running}</td><td class="t-data"></td></tr>
        {/if}
      </tbody>
    </table>
    {#if split}
      <div class="split" aria-hidden="true">
        <i class="p" style:--w={split.passed}></i><i class="d" style:--w={split.dropped}></i>
      </div>
      <p class="t-caption key"><span class="sw p"></span>{stage.words.passed} <span class="sw d"></span>{stage.words.dropped}<span class="wk"> this week</span></p>
    {/if}
  {/if}
</div>

<style>
  .tallies { display: grid; gap: var(--size-2); min-width: 0; }
  table { width: 100%; border-collapse: collapse; }
  th, td { padding: 6px 0; border-bottom: 1px solid var(--border-subtle); text-align: right; font-weight: 400; }
  th[scope="row"] { text-align: left; color: var(--fg-muted); letter-spacing: 0; text-transform: none; font-size: var(--text-secondary); }
  thead th { padding-top: 0; color: var(--fg-muted); border-bottom: 1px solid var(--fg); }
  td { width: 72px; font-weight: 500; }
  .now th, .now td { border-bottom: 0; }
  .now:first-of-type th, .now:first-of-type td { padding-top: var(--size-2); }
  .split { display: flex; height: 6px; margin-top: var(--size-1); background: var(--bg-subtle); border-radius: var(--radius-pill); overflow: hidden; }
  .split i { display: block; width: calc(var(--w) * 100%); transform-origin: left; }
  .split .p { background: var(--fg); }
  .split .d { background: repeating-linear-gradient(135deg, var(--fg-muted) 0 2px, transparent 2px 5px); }
  .key { display: flex; flex-wrap: wrap; align-items: center; gap: 4px; margin: 0; color: var(--fg-muted); }
  .sw { display: inline-block; width: 10px; height: 6px; margin-left: var(--size-2); border-radius: var(--radius-pill); }
  .sw:first-child { margin-left: 0; }
  .sw.p { background: var(--fg); }
  .sw.d { background: repeating-linear-gradient(135deg, var(--fg-muted) 0 2px, transparent 2px 5px); box-shadow: inset 0 0 0 1px var(--fg-muted); }
  .wk { margin-left: 2px; }
  @media (prefers-reduced-motion: no-preference) {
    .split i { animation: stg-fill 600ms 200ms var(--ease-studio) backwards; }
    .split .d { animation-delay: 380ms; }
  }
  @keyframes -global-stg-fill { from { scale: 0 1; } }
</style>
