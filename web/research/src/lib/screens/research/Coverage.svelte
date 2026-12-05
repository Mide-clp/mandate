<!--
  Coverage: the All assets stage, kind against stage. Each cell is a square whose ink area is its count (square root
  scale, so area reads as count), the count in mono beside it; an empty cell is a hairline dot. Hover lifts the cell
  outline; click or the arrow keys pick it (the picked cell's outline breathes when the stage is idle). The grid is
  one tab stop; arrows move by row and column, Enter filters the index.
  Props: rows ({ key, label }), cols ({ key, label }), count(row, col), picked ({ row, col } | null), onpick, onopen.
-->
<script lang="ts">
  let { rows, cols, count, picked = null, onpick, onopen, label }: {
    rows: { key: string; label: string }[]; cols: { key: string; label: string }[]; count: (r: string, c: string) => number;
    picked?: { row: string; col: string } | null; onpick: (row: string, col: string) => void; onopen?: (row: string, col: string) => void; label: string;
  } = $props();
  const max = $derived(Math.max(1, ...rows.flatMap((r) => cols.map((c) => count(r.key, c.key)))));
  const side = (n: number) => (n ? 8 + Math.sqrt(n / max) * 30 : 3);
  function keys(e: KeyboardEvent) {
    const ri = rows.findIndex((r) => r.key === picked?.row), ci = cols.findIndex((c) => c.key === picked?.col);
    const mv: Record<string, [number, number]> = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] };
    if (e.key === 'Enter' && picked) { onopen?.(picked.row, picked.col); return; }
    const d = mv[e.key];
    if (!d) return;
    e.preventDefault();
    const r = rows[Math.max(0, Math.min(rows.length - 1, (ri < 0 ? 0 : ri) + d[0]))], c = cols[Math.max(0, Math.min(cols.length - 1, (ci < 0 ? 0 : ci) + d[1]))];
    onpick(r.key, c.key);
  }
</script>

<div class="cov" data-component="Coverage" role="grid" tabindex="0" aria-label={label} onkeydown={keys} style:--cols={cols.length}>
  <div class="r head" role="row">
    <span role="columnheader" class="corner"><span class="sr-only">Kind</span></span>
    {#each cols as c (c.key)}<span role="columnheader" class="t-label ch">{c.label}</span>{/each}
  </div>
  {#each rows as r (r.key)}
    <div class="r" role="row">
      <span role="rowheader" class="rh">{r.label}</span>
      {#each cols as c (c.key)}
        {@const n = count(r.key, c.key)}
        {@const on = picked?.row === r.key && picked?.col === c.key}
        <button type="button" role="gridcell" class="cell" class:on class:zero={!n} tabindex="-1" aria-selected={on} aria-label={`${r.label}, ${c.label}: ${n}`}
          onclick={() => onpick(r.key, c.key)} ondblclick={() => onopen?.(r.key, c.key)}>
          <span class="sq" style:width={`${side(n)}px`} style:height={`${side(n)}px`}></span>
          <span class="t-data n">{n || ''}</span>
        </button>
      {/each}
    </div>
  {/each}
</div>

<style>
  .cov { display: grid; overflow-x: auto; outline: none; padding-bottom: var(--size-1); }
  .cov:focus-visible { box-shadow: 0 0 0 2px var(--ring); border-radius: var(--radius-md); }
  .r { display: grid; grid-template-columns: 140px repeat(var(--cols, 6), minmax(88px, 1fr)); align-items: center; min-width: 660px; border-bottom: 1px solid var(--border-subtle); }
  .r.head { border-bottom: 1px solid var(--fg); }
  .ch { padding: var(--size-2) var(--size-2); color: var(--fg-muted); }
  .rh { font-weight: 500; position: sticky; left: 0; background: var(--bg-app); z-index: 1; }
  .cell { position: relative; display: flex; align-items: center; gap: var(--size-2); height: 64px; padding: 0 var(--size-2); border: 0; border-left: 1px solid var(--border-subtle); background: none; color: var(--fg); cursor: default; }
  .cell::after { content: ""; position: absolute; inset: 4px; border: 1px solid transparent; border-radius: var(--radius-md); pointer-events: none; }
  .cell:hover::after { border-color: var(--border-strong); }
  .cell.on::after { border-color: var(--fg); border-width: 2px; }
  :global([data-idle]) .cell.on::after { animation: breathe 2400ms var(--ease-in-place) infinite; }
  @media (prefers-reduced-motion: reduce) { :global([data-idle]) .cell.on::after { animation: none; } }
  .sq { display: block; flex: none; background: var(--fg); border-radius: 1px; }
  .cell.zero .sq { border-radius: 50%; background: var(--border-strong); }
  .n { font-weight: 500; }
</style>
