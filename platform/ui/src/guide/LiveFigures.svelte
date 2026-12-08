<!--
  LiveFigures: the "Right now" block of a Guide, below a feature.
  Its figures are read live from the running app (live.svelte.ts).
  The app builds the rows from its own reads. Each value is in the words of the app ("Running", "$0.01 of $0.10 today").
  Nothing is calculated here. When the app has not answered, the block says so and does not show a number.
  Props: rows (LiveRow[]), ready (at least one read answered), heading (default "Right now"), source (the muted words
  after it, for example "read live from the app"), waiting (shown before a read answers), none (shown when reads
  answered but gave nothing for this block), wide (one column, for long values).
  Hooks: [data-component="LiveFigures"], [data-live-row], [data-tone].
-->
<script lang="ts">
  import type { LiveRow } from './types';
  let { rows, ready, heading = 'Right now', source = 'read live from the app', waiting = 'Waiting for the app. No number is shown until it answers.',
    none = 'The app gave no numbers for this yet.', wide = false }: {
    rows: LiveRow[]; ready: boolean; heading?: string; source?: string; waiting?: string; none?: string; wide?: boolean;
  } = $props();
</script>

<section class="figs" data-component="LiveFigures" aria-label={`${heading}, ${source}`}>
  <p class="head t-label"><span class="dot" aria-hidden="true"></span>{heading} <span class="muted">{source}</span></p>
  {#if rows.length}
    <dl class:wide>
      {#each rows as r (r.k)}
        <div class="row" data-live-row data-tone={r.tone}>
          <dt>{r.k}</dt>
          <dd><span class="v">{r.v}</span>{#if r.note}<span class="note">{r.note}</span>{/if}</dd>
        </div>
      {/each}
    </dl>
  {:else}
    <p class="none t-secondary">{ready ? none : waiting}</p>
  {/if}
</section>

<style>
  .figs { display: grid; color: var(--fg); gap: var(--size-2); margin-top: var(--size-2); padding: var(--size-3) var(--size-4); border: 1px solid var(--border); border-radius: var(--radius-md); }
  .head { display: flex; align-items: center; gap: var(--size-2); margin: 0; }
  .muted { color: var(--fg-muted); }
  .dot { width: var(--size-2); height: var(--size-2); border-radius: var(--radius-pill); background: var(--fg-success); }
  dl { display: grid; gap: 0; margin: 0; }
  .row { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: var(--size-3); padding: 6px 0; border-top: 1px solid var(--border-subtle); }
  .row:first-child { border-top: 0; }
  dt { font-weight: 500; color: var(--fg); }
  dd { display: grid; gap: 2px; margin: 0; }
  .v { font-family: var(--font-figure); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .note { color: var(--fg-muted); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .row[data-tone="off"] .v { color: var(--fg-muted); }
  .row[data-tone="wait"] .v { color: var(--fg-warning); }
  .wide .row { grid-template-columns: minmax(0, 1fr); gap: 2px; }
  .none { margin: 0; color: var(--fg-muted); }
</style>
