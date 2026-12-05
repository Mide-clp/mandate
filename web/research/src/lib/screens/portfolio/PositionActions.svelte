<!--
  PositionActions: one position's research and thesis, from the book (operator, 14 Oct 2026: "there's no way to run
  research/thesis from my portfolio"). The thesis chip (ThesisChip, linking to the asset page's Thesis block), where
  its research stands, then Research this and Build thesis (Rebuild thesis on a standing version, Build again after a
  failed build). A button only asks: the page opens the designed confirm with the cost and the budget. An action that
  cannot run now is shown unavailable with the core's plain reason (a currency, one already on its way, the kill
  switch, a pause, a spent budget, every AI service at its cap).
  Props: row (the position's PositionRow; null while it loads or when the core did not answer), ticker, subjectId,
  compact (the card's strip: chip and buttons, the research line as a caption), onresearch(row), onthesis(row),
  asking ('research' | 'thesis' | null: the confirm being read for this row).
  The last button opens the asset page (operator, 19 Oct 2026: "no place to click from a position to take you to its
  detailed page").
  Hooks: [data-position-actions={ticker}], [data-act="research" | "thesis" | "asset-page"], [data-research-line].
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import ThesisChip from '#lib/components/thesis/ThesisChip.svelte';
  import type { PositionRow } from './review-api';
  import { researchLine } from './research';

  let { row, ticker, subjectId, compact = false, onresearch, onthesis, asking = null }:
    { row: PositionRow | null; ticker: string; subjectId: string; compact?: boolean; onresearch: (r: PositionRow) => void; onthesis: (r: PositionRow) => void;
      asking?: 'research' | 'thesis' | null } = $props();

  const researchVerb = $derived(row?.last_researched ? 'Research again' : 'Research this');
  const thesisVerb = $derived(row?.thesis.label || 'Build thesis');
  const loading = 'Reading where its research and thesis stand.';
</script>

<div class="acts" class:compact data-position-actions={ticker}>
  <div class="state">
    <ThesisChip {subjectId} state={row?.thesis.state ?? null} name={ticker} />
    <span class="t-caption muted" data-research-line>{row ? researchLine(row) : 'Research state loading'}</span>
  </div>
  <div class="btns">
    <Button variant="neutral" size="sm" glyph="scan-search" data-act="research" aria-haspopup="dialog"
      unavailable={!row ? loading : row.why || undefined} pending={asking === 'research'} pendingLabel="Checking..."
      onclick={() => row && onresearch(row)}>{researchVerb}</Button>
    <Button variant="neutral" size="sm" glyph="file-text" data-act="thesis" aria-haspopup="dialog"
      unavailable={!row ? loading : row.thesis.action ? undefined : row.thesis.why || 'Nothing to build for it now.'} pending={asking === 'thesis'} pendingLabel="Checking..."
      onclick={() => row && onthesis(row)}>{thesisVerb}</Button>
    <Button variant="ghost" size="sm" glyph="arrow-up-right" href={`/research/assets/${encodeURIComponent(subjectId)}`} data-act="asset-page"
      aria-label={`Open ${ticker}'s asset page`}>Asset page</Button>
  </div>
  {#if !compact && row?.thesis.stale}<p class="t-caption muted stale">Out of date: {row.thesis.stale}.</p>{/if}
</div>

<style>
  .acts { display: grid; gap: var(--size-2); min-width: 0; }
  .state { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); min-width: 0; }
  .btns { display: flex; flex-wrap: wrap; gap: var(--size-2); }
  .muted { color: var(--fg-muted); }
  .stale { margin: 0; }
  .compact { padding: var(--size-2) var(--size-3); }
</style>
