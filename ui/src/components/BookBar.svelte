<!-- copy-lint-ignore-file: a trading desk part (paper trades, AI cost) that no Long Tail app renders yet. -->
<!--
  BookBar: shows the parts of the book. It is one 10 px bar.
  Each open position gets a segment for its share of the current value.
  Segments alternate ink tones, with paper gaps between them.
  The ticker shows below each segment that is wide enough to hold it.
  Hover or focus on a segment shows its share and value in the line above.
  On the first mount in a session, the bar grows from the left over 500 ms. Reduced motion: it draws at once.
  positions are { key, ticker, value }, with the value in the unit of the app.
  format prints the value (default: whole dollars). totalLabel names the line at rest.
  sessionKey records the first draw.
  Props: positions, format, totalLabel, ofWhat ("the book"), sessionKey, label (the slider name).
-->
<script lang="ts" module>
  export type BookPart = { key: string; ticker: string; value: number | null };
</script>

<script lang="ts">
  let { positions, format = (v: number) => `$${Math.round(v).toLocaleString('en-US')}`, totalLabel = 'Book value', ofWhat = 'the book', sessionKey = 'longtail.bookbar', label = 'Book by position' }: {
    positions: BookPart[]; format?: (v: number) => string; totalLabel?: string; ofWhat?: string; sessionKey?: string; label?: string;
  } = $props();
  /** Draws once per session. Later mounts show the end state. */
  const drawn = (() => { try { const seen = sessionStorage.getItem(sessionKey) === '1'; sessionStorage.setItem(sessionKey, '1'); return seen; } catch { return false; } })();
  const total = $derived(positions.reduce((s, p) => s + Math.max(0, p.value ?? 0), 0));
  const parts = $derived(positions.filter((p) => (p.value ?? 0) > 0).map((p) => ({ p, share: total ? (p.value ?? 0) / total : 0 })));
  let hot = $state<number | null>(null);
  const usd = (v: number) => format(v);
</script>

{#if parts.length}
  <figure class="book" class:drawn data-component="BookBar">
    <figcaption class="t-secondary line" aria-live="polite">
      {#if hot !== null && parts[hot]}<b>{parts[hot].p.ticker}</b> {Math.round(parts[hot].share * 100)}% of {ofWhat}, {usd(parts[hot].p.value ?? 0)}
      {:else}{totalLabel} <b class="t-data">{usd(total)}</b>{/if}
    </figcaption>
    <div class="bar" role="slider" tabindex="0" aria-label={label} aria-valuemin={0} aria-valuemax={parts.length - 1} aria-valuenow={hot ?? 0}
      aria-valuetext={`${parts[hot ?? 0].p.ticker}, ${Math.round(parts[hot ?? 0].share * 100)} percent of ${ofWhat}`}
      onkeydown={(e) => { if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') { e.preventDefault(); const d = e.key === 'ArrowLeft' ? -1 : 1; hot = Math.max(0, Math.min(parts.length - 1, (hot ?? -1) + d)); } }}
      onblur={() => (hot = null)} onmouseleave={() => (hot = null)}>
      {#each parts as x, i (x.p.key)}
        <span class="seg" class:on={hot === i} style:flex-grow={x.share} style:--i={i} role="presentation" onmouseenter={() => (hot = i)}>
          <i class="fill" class:alt={i % 2 === 1}></i>
          {#if x.share > 0.12}<span class="tk t-data">{x.p.ticker}</span>{/if}
        </span>
      {/each}
    </div>
  </figure>
{/if}

<style>
  .book { margin: var(--size-3) 0 var(--size-2); display: grid; gap: var(--size-2); }
  .line { color: var(--fg-muted); min-height: var(--text-secondary-lh); }
  .line b { color: var(--fg); font-weight: 500; }
  .bar { display: flex; gap: 2px; transform-origin: left; }
  .bar:focus-visible { outline-offset: 4px; }
  .seg { display: grid; gap: 4px; flex-basis: 0; min-width: 6px; cursor: default; }
  .fill { height: 10px; background: var(--fg); }
  .fill.alt { background: color-mix(in oklch, var(--fg) 55%, var(--bg-app)); }
  .seg:hover .fill, .seg.on .fill { background: var(--solid); }
  .tk { color: var(--fg-muted); font-size: var(--text-micro); }
  @media (prefers-reduced-motion: no-preference) { .book:not(.drawn) .bar { animation: book-grow 500ms var(--ease-enter) both; } }
  @keyframes -global-book-grow { from { scale: 0 1; } }
</style>
