<!--
  SignoffStrip: Home's sign-off row (migration 0032), the one Needs you row that is about several finds at once: how
  many finds wait for your sign-off before their deep dive, what one costs, the oldest wait, and Review, which opens
  /signoff. It sits above the stage so the most expensive decision is the first thing on the page; the stage below
  keeps the finds already researched. Props: row (the Needs you row of kind signoff).
  Hooks: [data-component="SignoffStrip"], [data-verb="Review"].
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import Glyph from '#lib/components/Glyph.svelte';
  import type { Decision } from '#lib/api';
  let { row }: { row: Decision } = $props();
</script>

<section class="strip" data-component="SignoffStrip" aria-labelledby="signoff-strip-h" data-row={`signoff:${row.entity_id}`}>
  <span class="mark" aria-hidden="true"><Glyph name="flask-conical" size={20} /></span>
  <div class="words">
    <p class="t-label kick">Action items · research approval</p>
    <h2 class="head" id="signoff-strip-h"><span class="n">{row.number}</span> {row.title?.replace(/^\d+ /, '')}</h2>
    <p class="t-secondary why">{row.why}</p>
  </div>
  <Button variant="primary" orb allowWhilePaused href="/research/admin/controls" data-verb="Review" aria-label={`Review: ${row.title}`}>Review the finds</Button>
</section>

<style>
  .strip { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: var(--size-4); margin-top: var(--size-6); padding: var(--size-4) var(--size-5); border: 1px solid var(--border-warning-subtle); border-left: 3px solid var(--fg-warning); border-radius: var(--radius-lg); background: var(--bg-warning-subtle); }
  .strip p, .strip h2 { margin: 0; }
  .mark { display: grid; place-items: center; width: var(--size-10); height: var(--size-10); border-radius: var(--radius-pill); background: var(--bg-warning); color: var(--fg-warning-strong); }
  .words { display: grid; gap: 2px; min-width: 0; }
  .kick { color: var(--fg-warning-strong); }
  .head { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; color: var(--fg); }
  .n { font-weight: 500; font-variant-numeric: tabular-nums; }
  .why { color: var(--fg-muted); text-wrap: pretty; }
  @media (width < 640px) {
    .strip { grid-template-columns: auto minmax(0, 1fr); }
    .strip :global(.btn-wrap), .strip > :global(a), .strip > :global(button) { grid-column: 1 / -1; }
  }
</style>
