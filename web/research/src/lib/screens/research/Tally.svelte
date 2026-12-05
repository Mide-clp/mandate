<!--
  Tally: a side column breakdown (revamp/research): one ruled line per part, the plain label left, the count right in
  mono, and under it a 2 px proportion rule against the largest part. A line with `onpick` is a button that takes the
  list there (opens and scrolls to that group, or applies that filter); the picked line is in ink.
  Props: items ({ key, label, n, note? }), onpick(key), picked (key), unit (caption under the list).
-->
<script lang="ts">
  type Item = { key: string; label: string; n: number; note?: string };
  let { items, onpick, picked = null, unit }: { items: Item[]; onpick?: (key: string) => void; picked?: string | null; unit?: string } = $props();
  const max = $derived(Math.max(1, ...items.map((i) => i.n)));
</script>

<ul class="tally" data-component="Tally">
  {#each items as it (it.key)}
    <li>
      {#if onpick}
        <button type="button" class="ln" aria-pressed={picked === it.key} onclick={() => onpick?.(it.key)}>
          <span class="lb">{it.label}{#if it.note}<span class="t-caption nt">{it.note}</span>{/if}</span><span class="t-data n">{it.n}</span>
          <span class="bar" aria-hidden="true"><i style:scale={`${it.n / max} 1`}></i></span>
        </button>
      {:else}
        <span class="ln">
          <span class="lb">{it.label}{#if it.note}<span class="t-caption nt">{it.note}</span>{/if}</span><span class="t-data n">{it.n}</span>
          <span class="bar" aria-hidden="true"><i style:scale={`${it.n / max} 1`}></i></span>
        </span>
      {/if}
    </li>
  {/each}
</ul>
{#if unit}<p class="t-caption unit">{unit}</p>{/if}

<style>
  .tally { margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  li { border-bottom: 1px solid var(--border-subtle); }
  .ln { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: baseline; column-gap: var(--size-3); row-gap: 4px; width: 100%; min-height: var(--size-8); padding: 6px 0 5px; border: 0; background: none; color: var(--fg); text-align: left; font: inherit; cursor: default; }
  button.ln:hover .lb { text-decoration: underline 1px; text-underline-offset: 3px; }
  button.ln[aria-pressed="false"] .lb { color: var(--fg); }
  .lb { display: flex; align-items: baseline; gap: var(--size-2); min-width: 0; }
  .nt { color: var(--fg-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .n { font-weight: 500; }
  .bar { grid-column: 1 / -1; position: relative; height: 2px; background: var(--border-subtle); overflow: hidden; }
  .bar i { position: absolute; inset: 0; background: var(--fg-muted); transform-origin: left; }
  button.ln[aria-pressed="true"] .bar i, button.ln:hover .bar i { background: var(--fg); }
  @media (width < 1024px) {
    .tally { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: var(--size-6); }
    .ln { min-height: var(--row-touch); }
  }
  .unit { margin: var(--size-2) 0 0; color: var(--fg-muted); }
</style>
