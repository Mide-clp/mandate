<!--
  VersionStrata: every AI role's instructions as a stack of versions, like rock strata. One row per role (newest
  use first); earlier versions are outlined blocks and the version in use is the filled block after them.
  The rows slide in from the left one after another the first time the card scrolls into view, and on hover the
  blocks in use step forward. The role names sit beside each row.
  Props: rows ({ label, earlier }[]: the role's plain name and how many earlier versions it has).
Shared by platform/ui (decision D23): each row may carry a note (Meme Desk's rule set versions: decisions and P&L under each); it marks itself for its
  first-sight settle.
  Props: rows ({ label, earlier, note? }[]), max (rows shown, default 8).
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  let { rows, max = 8 }: { rows: { label: string; earlier: number; note?: string }[]; max?: number } = $props();
  const shown = $derived(rows.slice(0, max));
</script>

<ul class="strata" data-component="VersionStrata" {@attach reveal(0)}>
  {#each shown as r, i (r.label)}
    <li style:--i={i}>
      <span class="name t-data">{r.label}</span>
      <span class="blocks">{#each { length: Math.min(r.earlier, 4) } as _, k (k)}<i class="old"></i>{/each}<i class="now"></i>{#if r.note}<span class="note t-data">{r.note}</span>{/if}</span>
    </li>
  {/each}
</ul>

<style>
  .strata { margin: 0; padding: 0; list-style: none; display: grid; gap: 4px; }
  li { display: grid; grid-template-columns: minmax(0, 200px) minmax(0, 1fr); align-items: center; gap: var(--size-3); }
  .name { color: var(--fg-muted); font-size: var(--text-micro); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .blocks { display: flex; gap: 3px; align-items: center; min-width: 0; }
  .note { margin-left: var(--size-2); color: var(--fg-muted); font-size: var(--text-micro); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  @media (width < 640px) { li { grid-template-columns: minmax(0, 1fr); } }
  .blocks i { width: 18px; height: 10px; border-radius: var(--radius-md); }
  .old { box-shadow: inset 0 0 0 1px var(--fg-muted); }
  .now { background: var(--fg); }
  @media (prefers-reduced-motion: no-preference) {
    .now { transition: translate 200ms var(--ease-studio); }
    :global(.pop:hover) .now { translate: 4px 0; }
    :global([data-reveal="wait"]) li { opacity: 0; }
    :global([data-reveal="in"]) li { animation: settings-strata-in 420ms calc(240ms + var(--i) * 55ms) var(--ease-studio) both; }
  }
  @keyframes -global-settings-strata-in { from { opacity: 0; translate: -18px 0; } }
</style>
