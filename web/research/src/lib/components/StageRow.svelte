<!--
  StageRow: one item at a pipeline stage with only the essentials (operator, 12 Oct 2026: the research pages were too
  noisy). Its name (a link to its detail page, where the claims, AI sessions, sources and transcripts live), chain and
  kind; one plain line of why; at most three short reasons; one key number with its label (money, a score out of 100);
  how long ago it got here; and what happens next. Its labels as small chips beside the name, the reason a feed listed it
  (Found) and the Scout's one-line thesis (Thesis) when the core sends them. The row's own verbs (Recheck, Watch, Reject) sit at its end, and an
  optional extra line under it (a running deep dive's step track). Hover draws the ink bar in the gutter (fx-row).
  Phone: the number, the age and the next step share one line under the why.
  Props: item (StageItem from GET /api/stages/{stage}), tone (ok, drop, wait, live; the tick's colour, always with
  words beside it), actions?(item), extra?(item) snippets.
  Hooks: [data-component="StageRow"][data-item=<id>][data-state], [data-next], [data-figure], [data-reason], [data-thesis].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { StageItem } from '#lib/screens/stages/api';
  import { figureText } from '#lib/screens/stages/flow';
  import RelativeTime from './RelativeTime.svelte';
  import LabelChips from './LabelChips.svelte';

  let { item, tone = 'wait', actions, extra }: { item: StageItem; tone?: 'ok' | 'drop' | 'wait' | 'live'; actions?: Snippet<[StageItem]>; extra?: Snippet<[StageItem]> } = $props();
  const fig = $derived(figureText(item.value, item.unit));
  const sub = $derived([item.kind ? item.kind[0].toUpperCase() + item.kind.slice(1) : null, item.chain].filter(Boolean).join(' on '));
</script>

<li class="row fx-row" data-component="StageRow" data-item={item.id} data-state={item.state} data-tone={tone}>
  <div class="main">
    <p class="head">
      {#if item.href}<a class="name" href={item.href}>{item.name}</a>{:else}<span class="name">{item.name}</span>{/if}
      {#if sub}<span class="t-caption sub">{sub}</span>{/if}
      {#if item.labels?.length}<LabelChips labels={item.labels} />{/if}
    </p>
    {#if item.why}<p class="why">{item.why}</p>{/if}
    {#if item.thesis}<p class="line thesis" data-thesis><span class="t-label k">Thesis</span><span>{item.thesis}</span></p>{/if}
    {#if item.reason && item.reason !== item.why}<p class="line t-secondary found" data-reason><span class="t-label k">Found</span><span>{item.reason}</span></p>{/if}
    {#if item.reasons?.length}
      <ul class="reasons t-secondary">{#each item.reasons.slice(0, 3) as r, i (i)}<li>{r}</li>{/each}</ul>
    {/if}
  </div>
  <p class="figure">
    {#if fig}<span class="t-data n" data-figure>{fig}{#if item.unit === 'score'}<small>/100</small>{/if}</span><span class="t-caption lbl">{item.value_label}</span>
    {/if}
  </p>
  <p class="when">
    <span class="t-secondary next" data-next><span class="tick" aria-hidden="true"></span>{item.next}</span>
    <span class="t-caption age"><RelativeTime at={item.at} compact /></span>
  </p>
  {#if actions}<div class="acts">{@render actions(item)}</div>{/if}
  {#if extra}<div class="extra">{@render extra(item)}</div>{/if}
</li>

<style>
  .row { display: grid; grid-template-columns: minmax(0, 1fr) 128px 220px auto; gap: var(--size-2) var(--size-5); align-items: start; padding: var(--size-4) 0; border-bottom: 1px solid var(--border-subtle); list-style: none; }
  p { margin: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px var(--size-2); min-width: 0; }
  .name { font-weight: 500; color: var(--fg); text-decoration: none; overflow-wrap: anywhere; }
  a.name { text-decoration: underline 1px transparent; text-underline-offset: 3px; }
  @media (hover: hover) { a.name:hover { text-decoration-color: var(--fg); } }
  .sub { color: var(--fg-muted); }
  .why { margin-top: 2px; text-wrap: pretty; max-width: 72ch; }
  .line { display: flex; align-items: baseline; gap: var(--size-2); margin-top: 2px; max-width: 72ch; text-wrap: pretty; }
  .line .k { flex: none; min-width: 6ch; color: var(--fg-muted); }
  .found { color: var(--fg-muted); }
  .reasons { display: flex; flex-wrap: wrap; gap: 2px var(--size-4); margin: var(--size-1) 0 0; padding: 0; list-style: none; color: var(--fg-muted); }
  .reasons li { position: relative; padding-left: 10px; }
  .reasons li::before { content: ""; position: absolute; left: 0; top: 0.65em; width: 4px; height: 4px; border-radius: var(--radius-pill); background: var(--fg-muted); }
  .figure { display: grid; justify-items: end; text-align: right; }
  .n { font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; }
  .n small { font-size: var(--text-micro); color: var(--fg-muted); font-weight: 400; }
  .lbl { color: var(--fg-muted); }
  .when { display: grid; gap: 2px; padding-top: 4px; }
  .next { display: inline-flex; align-items: baseline; gap: var(--size-2); color: var(--fg); }
  .tick { flex: none; width: 8px; height: 8px; border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1.5px var(--fg-muted); translate: 0 -1px; }
  [data-tone="ok"] .tick { background: var(--fg); box-shadow: none; }
  [data-tone="live"] .tick { background: var(--fg-success); box-shadow: none; }
  [data-tone="drop"] .tick { background: transparent; box-shadow: inset 0 0 0 1.5px var(--fg-danger); }
  .age { color: var(--fg-muted); padding-left: calc(8px + var(--size-2)); }
  .acts { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--size-2); }
  .extra { grid-column: 1 / -1; }
  @media (width < 1024px) {
    .row { grid-template-columns: minmax(0, 1fr) auto; }
    .main { grid-column: 1 / -1; }
    .figure { grid-column: 2; grid-row: 2; justify-items: end; }
    .when { grid-column: 1; grid-row: 2; }
    .acts { grid-column: 1 / -1; justify-content: flex-start; }
  }
</style>
