<!--
  StatusLozenge: glyph plus word plus colour, two words max, never truncated (colour skill pairing rule). Shared by
  platform/ui (decision D23). Thirteen tones map to the closed vocabulary; neutral tones carry no tint. The word can be
  overridden for the variants that carry a time or an amount ("Cooldown until 14:20", "Off by $0.01").
  Stages: a stage is not a status, so a console's lifecycle stage (the research app's Idea to Closed, Meme Desk's
  Screening to Closed) renders with status "stage" (glyph plus word, no tint) or "stage-quiet" (muted), its own word
  and its own glyph.
  Props: status, word, glyph (overrides the tone's glyph), flash (set when the value changed; the cell flashes once).
-->
<script lang="ts" module>
  export type Status = 'queued' | 'running' | 'done' | 'failed' | 'cancelled' | 'waiting' | 'cooldown' | 'vetoed' | 'dropped' | 'info' | 'log'
    | 'passed' | 'picked' | 'stage' | 'stage-quiet';
  const TABLE: Record<string, true> = Object.fromEntries(['queued', 'running', 'done', 'failed', 'cancelled', 'waiting', 'cooldown', 'vetoed', 'dropped', 'info', 'log', 'passed', 'picked', 'stage', 'stage-quiet'].map((k) => [k, true]));
  export const isStatus = (v: string): v is Status => v in TABLE;
</script>

<script lang="ts">
  import Glyph, { type GlyphName } from './Glyph.svelte';
  let { status, word, glyph: glyphOverride, flash = false }: { status: Status; word?: string; glyph?: GlyphName; flash?: boolean } = $props();
  const table: Record<Status, [string, GlyphName]> = {
    queued: ['Queued', 'clock'], running: ['Running', 'circle-dot'], done: ['Done', 'check'], failed: ['Failed', 'circle-x'],
    cancelled: ['Cancelled', 'ban'], waiting: ['Waiting on you', 'hand'], cooldown: ['Paused', 'pause'], vetoed: ['Passed', 'x'],
    dropped: ['Dropped', 'minus'], info: ['Info', 'info'], log: ['Log', 'text'],
    passed: ['Passed checks', 'shield-check'], picked: ['Picked', 'arrow-up-right'], stage: ['Stage', 'circle-dot'], 'stage-quiet': ['Stage', 'circle-dot'],
  };
  const [dflt, tableGlyph] = $derived(table[status] ?? table.info);
  const glyph = $derived(glyphOverride ?? tableGlyph);
</script>

<span class="lz" data-component="StatusLozenge" data-status={status} data-flash={flash ? 'true' : undefined}>
  <Glyph name={glyph} size={16} />
  <span class="word">{word ?? dflt}</span>
</span>

<style>
  .lz { display: inline-flex; align-items: center; gap: var(--size-1); height: var(--control-xs); padding: 0 var(--size-2) 0 6px; border-radius: var(--radius-chip); white-space: nowrap; font-family: var(--font-ui); font-size: var(--text-label); line-height: var(--text-label-lh); letter-spacing: 0; font-weight: 500; }
  .lz :global(.glyph) { width: 14px; height: 14px; }
  .lz[data-status="passed"] { background: var(--lozenge-bg-done); color: var(--lozenge-fg-done); }
  .lz[data-status="picked"] { background: var(--lozenge-bg-info); color: var(--lozenge-fg-info); }
  .lz[data-status="stage"], .lz[data-status="stage-quiet"] { background: transparent; color: var(--fg); padding-left: 0; }
  .lz[data-status="stage-quiet"] { color: var(--fg-muted); }
  .lz[data-status="queued"], .lz[data-status="cancelled"], .lz[data-status="dropped"], .lz[data-status="log"] { background: transparent; color: var(--fg-muted); padding-left: 0; }
  .lz[data-status="running"] { background: var(--lozenge-bg-running); color: var(--lozenge-fg-running); }
  .lz[data-status="info"] { background: var(--lozenge-bg-info); color: var(--lozenge-fg-info); }
  .lz[data-status="done"] { background: var(--lozenge-bg-done); color: var(--lozenge-fg-done); }
  .lz[data-status="waiting"] { background: var(--lozenge-bg-waiting); color: var(--lozenge-fg-waiting); }
  .lz[data-status="cooldown"] { background: var(--lozenge-bg-cooldown); color: var(--lozenge-fg-cooldown); }
  .lz[data-status="failed"] { background: var(--lozenge-bg-failed); color: var(--lozenge-fg-failed); }
  .lz[data-status="vetoed"] { background: var(--lozenge-bg-vetoed); color: var(--lozenge-fg-vetoed); }
</style>
