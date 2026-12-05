<!--
  StatusLozenge: glyph plus word plus colour, two words max, never truncated (colour skill pairing rule).
  Eleven statuses map to the closed vocabulary; neutral statuses carry no tint. The word can be overridden
  for the variants that carry a time or an amount ("Cooldown until 14:20", "Off by $0.01").
  Stages (revamp/research): the eight lifecycle stages in plain words (New find, Screened, Research done, Watching,
  Ready to trade, Holding (paper), Sold, Dropped) are neutral: glyph plus word, no tint, because a stage is not a
  status (skills index). Safety checks add two states: Passed checks (done tint) and Picked (info tint).
  Props: status, word, flash (set when the value changed; the cell flashes once).
-->
<script lang="ts" module>
  export type Status = 'queued' | 'running' | 'done' | 'failed' | 'cancelled' | 'waiting' | 'cooldown' | 'vetoed' | 'dropped' | 'info' | 'log'
    | Stage | 'passed' | 'picked';
  import { STAGES as ALL_STAGES, STAGE_WORD, type Stage as CopyStage } from '#lib/copy/stages';
  export type Stage = CopyStage;
  export const STAGES: Stage[] = [...ALL_STAGES];
  /** Plain stage words, from the one stage map in lib/copy/stages; also used for group headings. */
  export const stageWord: Record<string, string> = STAGE_WORD;
  export const isStatus = (v: string): v is Status => v in TABLE;
  const TABLE: Record<string, true> = Object.fromEntries(['queued', 'running', 'done', 'failed', 'cancelled', 'waiting', 'cooldown', 'vetoed', 'dropped', 'info', 'log', 'candidate', 'scouted', 'researched', 'watchlist', 'promoted', 'position', 'exited', 'passed', 'picked'].map((k) => [k, true]));
</script>

<script lang="ts">
  import Glyph, { type GlyphName } from './Glyph.svelte';
  let { status, word, flash = false }: { status: Status; word?: string; flash?: boolean } = $props();
  const table: Record<Status, [string, GlyphName]> = {
    queued: ['Queued', 'clock'], running: ['Running', 'circle-dot'], done: ['Done', 'check'], failed: ['Failed', 'circle-x'],
    cancelled: ['Cancelled', 'ban'], waiting: ['Waiting on you', 'hand'], cooldown: ['Paused', 'pause'], vetoed: [STAGE_WORD.vetoed, 'x'],
    dropped: [STAGE_WORD.dropped, 'minus'], info: ['Info', 'info'], log: ['Log', 'text'],
    candidate: [STAGE_WORD.candidate, 'sparkles'], scouted: [STAGE_WORD.scouted, 'scan-search'], researched: [STAGE_WORD.researched, 'flask-conical'],
    watchlist: [STAGE_WORD.watchlist, 'eye'], promoted: [STAGE_WORD.promoted, 'arrow-up-right'], position: [STAGE_WORD.position, 'coins'], exited: [STAGE_WORD.exited, 'check'],
    passed: ['Passed checks', 'shield-check'], picked: ['Picked', 'arrow-up-right'],
  };
  const [dflt, glyph] = $derived(table[status]);
</script>

<span class="lz t-label" data-component="StatusLozenge" data-status={status} data-flash={flash ? 'true' : undefined}>
  <Glyph name={glyph} size={16} />
  <span class="word">{word ?? dflt}</span>
</span>

<style>
  .lz { display: inline-flex; align-items: center; gap: var(--size-1); height: 20px; padding: 0 var(--size-2) 0 var(--size-1); border-radius: var(--radius-md); white-space: nowrap; text-transform: none; letter-spacing: 0; font-weight: 500; }
  .lz[data-status="passed"] { background: var(--lozenge-bg-done); color: var(--lozenge-fg-done); }
  .lz[data-status="picked"] { background: var(--lozenge-bg-info); color: var(--lozenge-fg-info); }
  .lz[data-status="candidate"], .lz[data-status="scouted"], .lz[data-status="researched"], .lz[data-status="watchlist"],
  .lz[data-status="promoted"], .lz[data-status="position"], .lz[data-status="exited"] { background: transparent; color: var(--fg); padding-left: 0; }
  .lz[data-status="candidate"], .lz[data-status="exited"] { color: var(--fg-muted); }
  .lz[data-status="queued"], .lz[data-status="cancelled"], .lz[data-status="dropped"], .lz[data-status="log"] { background: transparent; color: var(--fg-muted); padding-left: 0; }
  .lz[data-status="running"] { background: var(--lozenge-bg-running); color: var(--lozenge-fg-running); }
  .lz[data-status="info"] { background: var(--lozenge-bg-info); color: var(--lozenge-fg-info); }
  .lz[data-status="done"] { background: var(--lozenge-bg-done); color: var(--lozenge-fg-done); }
  .lz[data-status="waiting"] { background: var(--lozenge-bg-waiting); color: var(--lozenge-fg-waiting); }
  .lz[data-status="cooldown"] { background: var(--lozenge-bg-cooldown); color: var(--lozenge-fg-cooldown); }
  .lz[data-status="failed"] { background: var(--lozenge-bg-failed); color: var(--lozenge-fg-failed); }
  .lz[data-status="vetoed"] { background: var(--lozenge-bg-vetoed); color: var(--lozenge-fg-vetoed); }
</style>
