<!--
  RecentTimeline: what changed lately, in one feed (the asset page redesign, section 7): trades, thesis checks and
  locks, research, stage moves and, for a stock, filings, newest first, with filter chips by kind. An entry that also
  sits on the chart as a marker (a trade, a lock, a failed condition, finished research) shares its key with the
  marker: hovering either lights the other (`hot`, bindable). An entry newer than your last visit carries a margin dot.
  Shows the newest `limit` and folds the rest.
  Props: items (TimelineItem[]), hot (bindable key or null), since (ISO of your last visit, or null), limit (default 8).
  Hooks: [data-component="RecentTimeline"], [data-kind-filter={kind}], [data-entry={key}], [data-fresh].
-->
<script lang="ts" module>
  export type TimelineKind = 'trade' | 'thesis' | 'research' | 'stage' | 'filing';
  export type TimelineItem = { key: string; at: string; kind: TimelineKind; title: string; line?: string; href?: string; tone?: 'up' | 'down' | 'danger' | 'ok' };
  export const KIND_WORD: Record<TimelineKind, string> = { trade: 'Trades', thesis: 'Thesis', research: 'Research', stage: 'Stage', filing: 'Filings' };
</script>

<script lang="ts">
  import { whenText } from './words';
  let { items, hot = $bindable(null), since = null, limit = 8 }: { items: TimelineItem[]; hot?: string | null; since?: string | null; limit?: number } = $props();

  const sorted = $derived([...items].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)));
  const kinds = $derived([...new Set(sorted.map((i) => i.kind))]);
  let only = $state<TimelineKind | null>(null);
  let all = $state(false);
  const shown = $derived(sorted.filter((i) => !only || i.kind === only));
  const visible = $derived(all ? shown : shown.slice(0, limit));
  const isNew = (i: TimelineItem) => !!since && Date.parse(i.at) > Date.parse(since);
</script>

<div class="rt" data-component="RecentTimeline">
  {#if kinds.length > 1}
    <div class="chips" role="group" aria-label="Show only">
      <button type="button" class="chip t-label" aria-pressed={only === null} onclick={() => (only = null)}>All</button>
      {#each kinds as k (k)}<button type="button" class="chip t-label" data-kind-filter={k} aria-pressed={only === k} onclick={() => (only = only === k ? null : k)}>{KIND_WORD[k]}</button>{/each}
    </div>
  {/if}
  {#if visible.length}
    <ol>
      {#each visible as i (i.key)}
        <li data-entry={i.key} data-kind={i.kind} data-tone={i.tone} data-fresh={isNew(i) ? 'true' : undefined} class:hot={hot === i.key}
          onpointerenter={() => (hot = i.key)} onpointerleave={() => (hot = null)}>
          <span class="t-caption when" data-mask>{whenText(i.at)}</span>
          <span class="body">
            {#if i.href}<a class="t-secondary title link" href={i.href}>{i.title}</a>{:else}<span class="t-secondary title">{i.title}</span>{/if}
            {#if i.line}<span class="t-caption line">{i.line}</span>{/if}
          </span>
        </li>
      {/each}
    </ol>
    {#if shown.length > limit}
      <button type="button" class="more link t-secondary" aria-expanded={all} onclick={() => (all = !all)}>{all ? 'Show fewer' : `${shown.length - limit} older`}</button>
    {/if}
  {:else}
    <p class="t-secondary muted">Nothing recent.</p>
  {/if}
</div>

<style>
  .rt { display: grid; gap: var(--size-3); min-width: 0; }
  .chips { display: flex; flex-wrap: wrap; gap: var(--size-2); }
  .chip { height: var(--size-8); padding: 0 var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); color: var(--fg-muted); cursor: pointer; }
  .chip[aria-pressed="true"] { color: var(--fg); border-color: var(--fg); }
  @media (width < 1024px) { .chip { height: var(--row-touch, 44px); } }
  ol { display: grid; margin: 0; padding: 0; list-style: none; }
  li { position: relative; display: grid; grid-template-columns: minmax(0, 11rem) minmax(0, 1fr); gap: var(--size-3); padding: var(--size-2) 0 var(--size-2) var(--size-4); border-top: 1px solid var(--border-subtle); }
  @media (width < 640px) { li { grid-template-columns: minmax(0, 1fr); gap: 0; } }
  li::before { content: ""; position: absolute; left: 2px; top: calc(var(--size-2) + 7px); width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--fg-muted); }
  li[data-kind="trade"]::before { background: var(--fg); }
  li[data-tone="danger"]::before, li[data-tone="down"]::before { background: var(--fg-danger); }
  li[data-tone="ok"]::before, li[data-tone="up"]::before { background: var(--fg-success); }
  li.hot { background: var(--bg-subtle); }
  li[data-fresh="true"] { box-shadow: inset 2px 0 0 var(--color-mark); }
  .when { color: var(--fg-muted); }
  .body { display: grid; min-width: 0; }
  .title { color: var(--fg); overflow-wrap: anywhere; }
  .line { color: var(--fg-muted); }
  .muted { margin: 0; color: var(--fg-muted); }
  .more { justify-self: start; min-height: var(--size-8); color: var(--fg); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
</style>
