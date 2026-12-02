<!--
  BillTiles: our count against the AI companies' bills as a row of tiles, one per AI service and UTC day, oldest on
  the left. Each check has its own face, never colour alone: matches is a filled tile with a tick, differs a tile
  crossed out, no price yet half filled, and no bill (or not in yet) an empty dashed tile. The tiles flip over into
  place one after another the first time the card scrolls into view (a quarter turn in 3D), and lean back on hover.
  Props: tones (one 'success' | 'muted' | 'warning' | 'danger' per check, oldest first).
Shared by platform/ui (decision D23): it marks itself for its first-sight flip; the key words are props (Meme Desk: reconciled, no fill yet, expired).
  Props also: words ({ success, warning, muted, danger }), max (tiles shown, default 21), label.
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  type Tone = 'success' | 'muted' | 'warning' | 'danger';
  let { tones, words = { success: 'matches', warning: 'no price', muted: 'no bill', danger: 'differs' }, max = 21, label }: {
    tones: Tone[]; words?: Record<Tone, string>; max?: number; label?: string;
  } = $props();
  const shown = $derived(tones.slice(-max));
  const count = (t: Tone) => shown.filter((x) => x === t).length;
</script>

<div class="tiles" data-component="BillTiles" {@attach reveal(0)}>
  <div class="row" role="img" aria-label={label ?? (["success", "danger", "warning", "muted"] as Tone[]).filter((t) => count(t)).map((t) => `${count(t)} ${words[t]}`).join(", ")}>
    {#each shown as t, i (i)}
      <span class="tile" data-tone={t} style:--i={i}>
        {#if t === 'success'}<svg viewBox="0 0 16 16" role="presentation" focusable="false"><path d="M4 8.5l2.6 2.5L12 5.5" /></svg>
        {:else if t === 'danger'}<svg viewBox="0 0 16 16" role="presentation" focusable="false"><path d="M4.5 4.5l7 7M11.5 4.5l-7 7" /></svg>{/if}
      </span>
    {/each}
  </div>
  <ul class="key t-data">
    <li><b class="tile mini" data-tone="success"></b>{words.success}</li>
    {#if count('danger')}<li><b class="tile mini" data-tone="danger"></b>{words.danger}</li>{/if}
    <li><b class="tile mini" data-tone="warning"></b>{words.warning}</li>
    <li><b class="tile mini" data-tone="muted"></b>{words.muted}</li>
  </ul>
</div>

<style>
  .tiles { display: grid; gap: var(--size-3); perspective: 600px; }
  .row { display: flex; flex-wrap: wrap; gap: 6px; }
  .tile { display: grid; place-items: center; width: 26px; height: 26px; border-radius: var(--radius-md); box-shadow: inset 0 0 0 1.5px var(--fg); transform-origin: 50% 100%; }
  .tile svg { width: 16px; height: 16px; fill: none; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .tile[data-tone="success"] { background: var(--fg); }
  .tile[data-tone="success"] svg { stroke: var(--bg-app); }
  .tile[data-tone="danger"] svg { stroke: var(--fg-danger); }
  .tile[data-tone="danger"] { box-shadow: inset 0 0 0 1.5px var(--fg-danger); }
  .tile[data-tone="warning"] { background-image: linear-gradient(to top, var(--fg) 50%, transparent 50%); }
  .tile[data-tone="muted"] { box-shadow: none; outline: 1.5px dashed var(--fg-muted); outline-offset: -1.5px; }
  .key { display: flex; flex-wrap: wrap; gap: var(--size-3); margin: 0; padding: 0; list-style: none; color: var(--fg-muted); font-size: var(--text-micro); }
  .key li { display: inline-flex; align-items: center; gap: 4px; }
  .tile.mini { width: 10px; height: 10px; border-radius: var(--radius-md); }
  @media (prefers-reduced-motion: no-preference) {
    .row .tile { transition: rotate 220ms var(--ease-studio); }
    :global(.pop:hover) .row .tile { rotate: x 18deg; }
    :global([data-reveal="wait"]) .row .tile { opacity: 0; }
    :global([data-reveal="in"]) .row .tile { animation: money-tile-flip 460ms calc(220ms + var(--i) * 50ms) var(--ease-studio) both; }
  }
  @keyframes -global-money-tile-flip { from { opacity: 0; rotate: x -90deg; } }
</style>
