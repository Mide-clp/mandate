<!--
  Sheet: the dense table. Props: columns: {key, label, align?, mono?, width?}[], rows: Record<string, unknown>[],
  rowKey, onselect?(row), selected?, cell snippet (optional custom rendering).
  Keyboard: J/K move, Enter opens (onopen), Space peeks (onpeek). Hooks: data-sheet, tr[data-key].
-->
<script lang="ts" generics="T extends Record<string, unknown>">
  import type { Snippet } from 'svelte';
  type Col = { key: string; label: string; align?: 'left' | 'right'; mono?: boolean; width?: string };
  let { columns, rows, rowKey, onopen, onpeek, cell, empty = 'none yet' }:
    { columns: Col[]; rows: T[]; rowKey: (r: T) => string; onopen?: (r: T) => void; onpeek?: (r: T) => void; cell?: Snippet<[Col, T]>; empty?: string } = $props();
  let cursor = $state(-1);
  function key(e: KeyboardEvent) {
    if (!rows.length) return;
    if (e.key === 'j' || e.key === 'ArrowDown') { cursor = Math.min(rows.length - 1, cursor + 1); e.preventDefault(); }
    else if (e.key === 'k' || e.key === 'ArrowUp') { cursor = Math.max(0, cursor - 1); e.preventDefault(); }
    else if (e.key === 'Enter' && cursor >= 0) { onopen?.(rows[cursor]); }
    else if (e.key === ' ' && cursor >= 0) { onpeek?.(rows[cursor]); e.preventDefault(); }
  }
</script>

<div class="wrap" data-sheet tabindex="0" onkeydown={key} role="grid" aria-rowcount={rows.length}>
  <table class="sheet">
    <thead><tr>{#each columns as c}<th class="label" style:text-align={c.align ?? 'left'} style:width={c.width}>{c.label}</th>{/each}</tr></thead>
    <tbody>
      {#if !rows.length}<tr><td class="muted" colspan={columns.length}>{empty}</td></tr>{/if}
      {#each rows as r, i (rowKey(r))}
        <tr data-key={rowKey(r)} class:cursor={i === cursor} onclick={() => { cursor = i; onpeek?.(r); }} ondblclick={() => onopen?.(r)}>
          {#each columns as c}
            <td class:mono={c.mono} style:text-align={c.align ?? 'left'}>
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
  th { font-weight: 500; padding: var(--size-1) var(--space-cell) var(--size-1) 0; border-bottom: 1px solid var(--line-rule); white-space: nowrap; }
  td { padding: var(--space-row) var(--space-cell) var(--space-row) 0; border-bottom: 1px solid var(--line-hair); vertical-align: top; }
  tr.cursor td { background: var(--bg-inset); }
  tbody tr:hover td { background: var(--bg-inset); }
</style>
