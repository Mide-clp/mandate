<!--
  BookBar: what the book is made of (docs/design/wireframes/home.md). One 10 px bar split by each open position's
  share of the current value, in alternating ink tones separated by paper gaps, with the ticker under each segment
  wide enough to hold it; a segment hovered or focused shows its share and value in the line above. The bar grows
  from the left over 500 ms the first time it mounts in a session. Reduced motion: drawn at once.
  Props: positions (Holding[]).
-->
<script lang="ts">
  import type { Holding } from '#lib/api';
  let { positions }: { positions: Holding[] } = $props();
  /** Drawn once per session: later mounts show the finished state. */
  const drawn = (() => { try { const seen = sessionStorage.getItem('mandate.bookbar') === '1'; sessionStorage.setItem('mandate.bookbar', '1'); return seen; } catch { return false; } })();
  const total = $derived(positions.reduce((s, p) => s + Math.max(0, p.value ?? 0), 0));
  const parts = $derived(positions.filter((p) => (p.value ?? 0) > 0).map((p) => ({ p, share: total ? (p.value ?? 0) / total : 0 })));
  let hot = $state<number | null>(null);
  const usd = (v: number) => `$${Math.round(v).toLocaleString('en-US')}`;
</script>

{#if parts.length}
  <figure class="book" class:drawn data-component="BookBar">
    <figcaption class="t-secondary line" aria-live="polite">
      {#if hot !== null && parts[hot]}<b>{parts[hot].p.ticker}</b> {Math.round(parts[hot].share * 100)}% of the book, {usd(parts[hot].p.value ?? 0)}
      {:else}Book value <b class="t-data">{usd(total)}</b>{/if}
    </figcaption>
    <div class="bar" role="slider" tabindex="0" aria-label="Book by position" aria-valuemin={0} aria-valuemax={parts.length - 1} aria-valuenow={hot ?? 0}
      aria-valuetext={`${parts[hot ?? 0].p.ticker}, ${Math.round(parts[hot ?? 0].share * 100)} percent of the book`}
      onkeydown={(e) => { if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') { e.preventDefault(); const d = e.key === 'ArrowLeft' ? -1 : 1; hot = Math.max(0, Math.min(parts.length - 1, (hot ?? -1) + d)); } }}
      onblur={() => (hot = null)} onmouseleave={() => (hot = null)}>
      {#each parts as x, i (x.p.subject_id)}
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
