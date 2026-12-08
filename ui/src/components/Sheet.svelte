<!--
  Sheet: the dense table.
  Head row: filled (bg.muted), with hairlines above and below, and 12/16 medium muted labels in the label role.
  Body rows: 14/20, with hairlines between them and a quiet hover fill.
  Props: columns: {key, label, align?, figure? (the figure role: tabular, right for amounts), mono? (the code face, for
  addresses and hashes), width?}[], rows: Record<string, unknown>[], rowKey, onselect?(row), selected?, cell snippet
  (optional custom rendering), label (the accessible name of the scroll region, default "Table").
  Sorting: a column with sortable gets a head button and aria-sort.
  The button sorts by sortValue(row) (default row[key]). Text sorts ascending first and figures descending first.
  The next press reverses the order. Absent values stay last in the two directions.
  sort is bindable. With onsort, the app sorts (for example, on its server), and Sheet shows the rows as given.
  maxHeight: the body scrolls inside the box, and the head stays in place (sticky).
  Help in the head: the help of a column puts an InfoTip mark after the label, next to the sort button, not in it.
  help is a help key from the app copy, or { text, term } from the copy.
  The headTip snippet (column) is for other content that an app wants there (its own InfoTip with a dotted word, a unit).
  Keyboard: J/K move, Enter opens (onopen), Space peeks (onpeek). Hooks: data-sheet, tr[data-key], th[aria-sort].
-->
<script lang="ts" module>
  import type { SortState, SortValue } from '../table/sort';
  export type SheetColumn<T = Record<string, unknown>> = {
    key: string; label: string; align?: 'left' | 'right'; mono?: boolean; figure?: boolean; width?: string;
    sortable?: boolean; sortValue?: (r: T) => SortValue;
    /** A help key in the app copy (setHelp), or the sentence and glossary term from the copy. */
    help?: string | { text: string; term?: string };
    /** mark (default): a help mark after the label. word: the label is the dotted word, and a sortable column gets a
     *  separate sort button with arrows only, next to it. */
    helpForm?: 'mark' | 'word';
  };
</script>

<script lang="ts" generics="T extends Record<string, unknown>">
  import type { Snippet } from 'svelte';
  import { sortRows, nextSort } from '../table/sort';
  import InfoTip from './tips/InfoTip.svelte';
  type Col = SheetColumn<T>;
  let { columns, rows, rowKey, onopen, onpeek, cell, headTip, empty = 'Nothing here yet.', label = 'Table', sort = $bindable(null), onsort, maxHeight, sortLabel = (l: string) => `Sort by ${l}` }:
    { columns: Col[]; rows: T[]; rowKey: (r: T) => string; onopen?: (r: T) => void; onpeek?: (r: T) => void; cell?: Snippet<[Col, T]>; headTip?: Snippet<[Col]>; empty?: string; label?: string;
      sort?: SortState; onsort?: (s: SortState) => void; maxHeight?: string; sortLabel?: (label: string) => string } = $props();
  const shown = $derived.by(() => {
    if (!sort || onsort) return rows;
    const col = columns.find((c) => c.key === sort!.key);
    if (!col) return rows;
    const val = col.sortValue ?? ((r: T) => r[col.key] as SortValue);
    return sortRows(rows, val, sort.dir);
  });
  function press(c: Col) {
    sort = nextSort(sort, c.key, c.figure);
    onsort?.(sort);
  }
  const ariaSort = (c: Col) => (!c.sortable ? undefined : sort?.key === c.key ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none');
  let cursor = $state(-1);
  function key(e: KeyboardEvent) {
    if (!shown.length || (e.target as HTMLElement).closest('th')) return;
    if (e.key === 'j' || e.key === 'ArrowDown') { cursor = Math.min(shown.length - 1, cursor + 1); e.preventDefault(); }
    else if (e.key === 'k' || e.key === 'ArrowUp') { cursor = Math.max(0, cursor - 1); e.preventDefault(); }
    else if (e.key === 'Enter' && cursor >= 0) { onopen?.(shown[cursor]); }
    else if (e.key === ' ' && cursor >= 0) { onpeek?.(shown[cursor]); e.preventDefault(); }
  }
</script>

{#snippet arrows(c: Col)}<svg viewBox="0 0 16 16" aria-hidden="true" data-dir={sort?.key === c.key ? sort.dir : 'none'}><path class="arr-asc" d="M5 6.5 8 3.5l3 3" /><path class="arr-desc" d="M5 9.5l3 3 3-3" /></svg>{/snippet}

<!-- The scroll box takes the J and K keys. The table keeps its native table semantics.
     A grid role here needs grid rows, and the rows of a table are not grid rows. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="wrap" class:scroll={!!maxHeight} style:max-height={maxHeight} data-sheet tabindex="0" onkeydown={key} role="region" aria-label={label}>
  <table class="sheet" aria-rowcount={rows.length + 1}>
    <thead><tr>{#each columns as c}
      <th class="label" style:text-align={c.align ?? 'left'} style:width={c.width} aria-sort={ariaSort(c)}>
        {#if c.help && c.helpForm === 'word'}
          <span class="headword" class:end={c.align === 'right'}>{#if typeof c.help === 'string'}<InfoTip label={c.label} helpKey={c.help}>{c.label}</InfoTip>{:else}<InfoTip label={c.label} text={c.help.text} term={c.help.term}>{c.label}</InfoTip>{/if}{#if c.sortable}<button type="button" class="sort only" aria-label={sortLabel(c.label)} onclick={() => press(c)}>{@render arrows(c)}</button>{/if}</span>
        {:else}
          {#if c.sortable}
            <button type="button" class="sort" class:end={c.align === 'right'} onclick={() => press(c)}><span>{c.label}</span>{@render arrows(c)}</button>
          {:else}{c.label}{/if}{#if c.help}{#if typeof c.help === 'string'}<InfoTip label={c.label} helpKey={c.help} />{:else}<InfoTip label={c.label} text={c.help.text} term={c.help.term} />{/if}{/if}
        {/if}{#if headTip}{@render headTip(c)}{/if}
      </th>{/each}</tr></thead>
    <tbody>
      {#if !rows.length}<tr><td class="muted" colspan={columns.length}>{empty}</td></tr>{/if}
      {#each shown as r, i (rowKey(r))}
        <tr data-key={rowKey(r)} class:cursor={i === cursor} onclick={() => { cursor = i; onpeek?.(r); }} ondblclick={() => onopen?.(r)}>
          {#each columns as c}
            <td class:mono={c.mono} class:num={c.figure} style:text-align={c.align ?? 'left'}>
              {#if cell}{@render cell(c, r)}{:else}{r[c.key] ?? ''}{/if}
            </td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .wrap { overflow-x: auto; outline: none; }
  .wrap:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .wrap.scroll { overflow-y: auto; }
  .wrap.scroll th { position: sticky; top: 0; z-index: 1; }
  .sort { display: inline-flex; align-items: center; gap: 4px; margin: 0 -4px; padding: 2px 4px; border: 0; border-radius: var(--radius-chip, var(--radius-sm)); background: none; color: inherit; font: inherit; cursor: pointer; }
  .sort.end { flex-direction: row-reverse; }
  .headword { display: inline-flex; align-items: center; gap: 2px; }
  .headword.end { flex-direction: row-reverse; }
  .sort.only { margin: 0; padding: 2px; }
  @media (hover: hover) { .sort:hover { color: var(--fg); background: var(--bg-element-hover); } }
  .sort:focus-visible { outline: 2px solid var(--ring); outline-offset: 0; }
  th[aria-sort='ascending'] .sort, th[aria-sort='descending'] .sort { color: var(--fg); }
  .sort svg { width: 12px; height: 12px; flex: none; fill: none; stroke: currentColor; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
  .sort svg path { opacity: 0.35; }
  .sort svg[data-dir='asc'] .arr-asc, .sort svg[data-dir='desc'] .arr-desc { opacity: 1; }
  .sort svg[data-dir='asc'] .arr-desc, .sort svg[data-dir='desc'] .arr-asc { opacity: 0; }
  .sheet { width: 100%; }
  th { height: var(--row-head); padding: 0 var(--size-3); background: var(--bg-muted, var(--bg-subtle)); color: var(--fg-muted); border-block: 1px solid var(--border-subtle); white-space: nowrap; }
  td { height: var(--row-action); padding: var(--size-2) var(--size-3); vertical-align: middle; }
  td.num, td.mono { font-size: var(--text-body); line-height: var(--text-body-lh); }
  tbody tr + tr td { border-top: 1px solid var(--border-subtle); }
  /* A film of the ink. Thus the hover and the cursor are visible on all surfaces (page, card, popover) in the two themes. */
  tr.cursor td { background: color-mix(in oklch, var(--fg) 6%, transparent); }
  @media (hover: hover) { tbody tr:hover td { background: color-mix(in oklch, var(--fg) 4%, transparent); } }
</style>
