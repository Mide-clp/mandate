<!--
  StagePage: the body every stage page shares (wireframe docs/design/wireframes/stages.md). Under the masthead the
  stage rail (StageRail, this stage current) takes the tab strip's place. Then the lede (which stage this is, what it
  does in one plain line, what it is doing now in the core's words) beside the stage's own on and off switch
  (StageControl banner) and its counts (StageTallies). Then the items in the core's groups, each a calm StageRow;
  a group shows its first six and opens the rest on request. Details stay one click away on each item's own page.
  Above the groups, LabelFilter narrows every group to one label (Meme, Protocol, ...) when the items carry labels.
  A queued job whose why is the core's plain wait (an AI service's own cap or switch) keeps the raw reason behind a
  disclosure under its row.
  Props: stage (a page key), screen (its screens.ts id), title; snippets top? (above the groups: Find new's sources),
  actions?(item), extra?(item); tone?(item) overrides the row tick; shape?(item) rewrites an item before it shows.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Screen, BlockHead, Columns, Skeleton, Inspector, LabelFilter } from '#lib/components';
  import { countLabels, hasLabel, NO_LABEL } from '#lib/labels';
  import StageRail from '#lib/components/StageRail.svelte';
  import StageTallies from '#lib/components/StageTallies.svelte';
  import StageRow from '#lib/components/StageRow.svelte';
  import Banner from '#lib/shell/Banner.svelte';
  import StageControl from '#lib/screens/controls/StageControl.svelte';
  import RawDisclosure from '#lib/screens/activity/RawDisclosure.svelte';
  import { useStages, useStagePage } from './query';
  import { stepOf, placeOf, stationFigure } from './flow';
  import type { PageKey, StageItem, StageGroup, StagePage as Page } from './api';

  let { stage, title, top, actions, extra, tone, shape }: {
    stage: PageKey; title: string; top?: Snippet<[Page]>; actions?: Snippet<[StageItem]>; extra?: Snippet<[StageItem]>;
    tone?: (it: StageItem) => 'ok' | 'drop' | 'wait' | 'live' | undefined;
    /** Rewrites an item before it is shown (Deep research puts a failure's raw error into plain words). */
    shape?: (it: StageItem) => StageItem;
  } = $props();
  const rail = useStages();
  const q = useStagePage(() => stage);
  const p = $derived(q.data);
  const step = $derived(stepOf(stage));
  const entry = $derived(p?.stage ?? rail.data?.stages.find((s) => s.key === stage));
  const SHOW = 6;
  let open = $state<Record<string, boolean>>({});
  const OK = ['passed', 'done', 'high', 'watchlist', 'gated', 'picked', 'awaiting_signoff'];
  const DROP = ['dropped', 'failed', 'low', 'interrupted', 'vetoed', 'signoff_rejected'];
  const LIVE = ['running', 'gating'];
  const toneOf = (it: StageItem) => tone?.(it) ?? (OK.includes(it.state) ? 'ok' : DROP.includes(it.state) ? 'drop' : LIVE.includes(it.state) ? 'live' : 'wait');
  const NOW = ['waiting', 'running', 'queued'];
  const emptyLine = (g: StageGroup) => (NOW.includes(g.key) ? 'None right now.' : 'None in the last 7 days.');
  // The label filter: every item the page holds, counted by label; one label at a time narrows every group.
  let label = $state<string | null>(null);
  const everything = $derived((p?.groups ?? []).flatMap((g) => g.items));
  const counts = $derived(countLabels(everything, (it) => it.labels));
  const visible = (g: StageGroup) => g.items.filter((it) => hasLabel(it.labels, label));
  const labelWord = (l: string) => (l === NO_LABEL ? 'with no label' : l);
  // A queued job's why is the core's plain words (an AI service's own cap, say); the worker's raw reason stays one
  // click away.
  const rawWait = (it: StageItem) => it.state === 'queued' && !!it.error?.startsWith('waiting:');
</script>

{#snippet rowExtra(it: StageItem)}
  {@render extra?.(it)}
  {#if rawWait(it)}<RawDisclosure label="Show the raw reason" text={it.error ?? ''} />{/if}
{/snippet}

<Screen id={step.screen} {title} mastMeta={entry ? stationFigure(entry).n + ' ' + stationFigure(entry).caption : undefined}>
  {#snippet strip()}<StageRail stages={rail.data?.stages} current={stage} />{/snippet}
  {#snippet decision()}
    <Columns>
      {#snippet main()}
        <div class="head">
        <div class="lede" data-stage-lede={stage}>
          {#if entry}
            <p class="t-label kick">{placeOf(stage)}</p>
            <p class="explain">{step.explain}</p>
            <p class="now t-secondary" data-lede>{entry.line}</p>
          {:else if q.isError}
            <Banner kind="unavailable" heading="The core API is not answering." text={`GET /api/stages/${stage}: ${(q.error as Error).message}.`} action={{ label: 'Retry', onclick: () => q.refetch() }} />
          {:else}<Skeleton lines={2} />{/if}
        </div>
        <section aria-label={`${step.label} counts`} class="counts"><StageTallies stage={entry} /></section>
        </div>
      {/snippet}
      {#snippet side()}
        <section aria-labelledby={`st-${stage}-ctl`} class="side">
          <BlockHead id={`st-${stage}-ctl`} label="This stage" meta="on or off" />
          <StageControl stage={stage} variant="banner" />
        </section>
      {/snippet}
    </Columns>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    <div class="stack">
      {#if p && top}{@render top(p)}{/if}
      {#if p && counts.length}<LabelFilter {counts} total={everything.length} bind:value={label} label={`Filter ${step.label} by label`} />{/if}
      {#if p}
        {#each p.groups as g (g.key)}
          {@const items = visible(g)}
          {@const more = items.length > SHOW && !open[g.key]}
          <section aria-labelledby={`st-${stage}-${g.key}`} data-group={g.key}>
            <BlockHead id={`st-${stage}-${g.key}`} label={g.label} meta={label === null ? `${g.total}${g.meta ? ` · ${g.meta}` : ''}` : `${items.length} ${labelWord(label)} of the ${g.items.length} shown`} />
            {#if items.length}
              <ul class="rows">
                {#each more ? items.slice(0, SHOW) : items as raw (raw.id)}
                  {@const it = shape ? shape(raw) : raw}
                  <StageRow item={it} tone={toneOf(it)} {actions} extra={extra || rawWait(it) ? rowExtra : undefined} />
                {/each}
              </ul>
              {#if more}
                <button type="button" class="more t-secondary" data-more={g.key} onclick={() => (open[g.key] = true)}>Show {items.length - SHOW} more</button>
              {:else if label === null && g.total > g.items.length}
                <p class="t-secondary cap">Showing the latest {g.items.length} of {g.total}.</p>
              {/if}
            {:else if label !== null && g.items.length}
              <p class="t-secondary none" data-empty={g.key}>None {labelWord(label)} here.</p>
            {:else}
              <p class="t-secondary none" data-empty={g.key}>{emptyLine(g)}</p>
            {/if}
          </section>
        {/each}
      {:else if q.isError}
        <p class="t-secondary none" data-stage-error>This stage cannot be read right now. The rest of the console still works; Retry above asks again.</p>
      {:else}<Skeleton lines={6} />{/if}
    </div>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Item" />{/snippet}
</Screen>

<style>
  /* The lede and the counts share the main column (side by side on a wide desk), so the side column holds only the
     switch and neither column leaves a dead block beside the other. */
  .head { display: grid; gap: var(--size-6); align-items: start; padding-top: var(--size-4); border-top: 2px solid var(--fg); }
  @media (width >= 1280px) { .head { grid-template-columns: minmax(0, 1fr) minmax(240px, 300px); gap: var(--size-8); } }
  .lede { display: grid; gap: var(--size-3); align-content: start; }
  .kick { margin: 0; color: var(--fg-muted); }
  .explain { margin: 0; max-width: 34ch; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; text-wrap: balance; }
  .now { margin: 0; max-width: 64ch; color: var(--fg-muted); text-wrap: pretty; }
  .side { display: grid; gap: var(--size-4); }
  .stack { display: grid; gap: var(--size-10); }
  .rows { margin: 0; padding: 0; list-style: none; }
  .none, .cap { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .more { margin-top: var(--size-3); padding: 0; border: 0; background: none; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }
</style>
