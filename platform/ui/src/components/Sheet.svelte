<!--
  Sheet: the dense table (BoardUI table structure): a filled head row (bg.muted, hairlines above and below, 12/16
  medium muted labels in the label role), body rows 14/20 with hairlines between them and a quiet hover fill.
  Props: columns: {key, label, align?, figure? (the figure role: tabular, right for amounts), mono? (the code face, for
  addresses and hashes), width?}[], rows: Record<string, unknown>[], rowKey, onselect?(row), selected?, cell snippet
  (optional custom rendering), label (the scroll region's accessible name, default "Table").
  Keyboard: J/K move, Enter opens (onopen), Space peeks (onpeek). Hooks: data-sheet, tr[data-key].
-->
<script lang="ts" generics="T extends Record<string, unknown>">
  import type { Snippet } from 'svelte';
  type Col = { key: string; label: string; align?: 'left' | 'right'; mono?: boolean; figure?: boolean; width?: string };
  let { columns, rows, rowKey, onopen, onpeek, cell, empty = 'none yet', label = 'Table' }:
    { columns: Col[]; rows: T[]; rowKey: (r: T) => string; onopen?: (r: T) => void; onpeek?: (r: T) => void; cell?: Snippet<[Col, T]>; empty?: string; label?: string } = $props();
  let cursor = $state(-1);
  function key(e: KeyboardEvent) {
    if (!rows.length) return;
    if (e.key === 'j' || e.key === 'ArrowDown') { cursor = Math.min(rows.length - 1, cursor + 1); e.preventDefault(); }
    else if (e.key === 'k' || e.key === 'ArrowUp') { cursor = Math.max(0, cursor - 1); e.preventDefault(); }
    else if (e.key === 'Enter' && cursor >= 0) { onopen?.(rows[cursor]); }
    else if (e.key === ' ' && cursor >= 0) { onpeek?.(rows[cursor]); e.preventDefault(); }
  }
</script>

<!-- The scroll box takes the J and K keys; the table keeps its native table semantics (a role of grid here would need
     grid rows, which a table's rows are not). -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="wrap" data-sheet tabindex="0" onkeydown={key} role="region" aria-label={label}>
  <table class="sheet" aria-rowcount={rows.length + 1}>
    <thead><tr>{#each columns as c}<th class="label" style:text-align={c.align ?? 'left'} style:width={c.width}>{c.label}</th>{/each}</tr></thead>
    <tbody>
      {#if !rows.length}<tr><td class="muted" colspan={columns.length}>{empty}</td></tr>{/if}
      {#each rows as r, i (rowKey(r))}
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
  .wrap:focus-visible { outline: 2px solid var(--fg-primary); outline-offset: 2px; }
  .sheet { width: 100%; }
  th { height: var(--row-head); padding: 0 var(--size-3); background: var(--bg-muted, var(--bg-subtle)); color: var(--fg-muted); border-block: 1px solid var(--border-subtle); white-space: nowrap; }
  td { height: var(--row-action); padding: var(--size-2) var(--size-3); vertical-align: middle; }
  td.num, td.mono { font-size: var(--text-body); line-height: var(--text-body-lh); }
  tbody tr + tr td { border-top: 1px solid var(--border-subtle); }
  /* A film of the ink, so the hover and the cursor read on any surface (page, card, popover) in both themes. */
  tr.cursor td { background: color-mix(in oklch, var(--fg) 6%, transparent); }
  @media (hover: hover) { tbody tr:hover td { background: color-mix(in oklch, var(--fg) 4%, transparent); } }
</style>
