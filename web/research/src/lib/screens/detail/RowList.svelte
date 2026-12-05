<!--
  RowList: the side column's short lists (reports, deep dives, facts, sentences). One row is a name in ink over a
  muted line, with an optional mono figure right-aligned and an optional link on the whole row (component-composition
  list row). Rows with an href are links with the row cursor band on hover and focus.
  Props: rows ({ key, name, line?, figure?, href?, status? }), status renders a StatusLozenge before the name.
-->
<script lang="ts" module>
  import type { Status } from '#lib/components/StatusLozenge.svelte';
  export type Row = { key: string; name: string; line?: string; figure?: string; href?: string; status?: Status; word?: string; external?: boolean };
</script>

<script lang="ts">
  import StatusLozenge from '#lib/components/StatusLozenge.svelte';
  let { rows, ordered = false }: { rows: Row[]; ordered?: boolean } = $props();
</script>

<svelte:element this={ordered ? 'ol' : 'ul'} class="rows" data-rows data-component="RowList">
  {#each rows as r (r.key)}
    <li data-row>
      <svelte:element this={r.href ? 'a' : 'div'} class="row" href={r.href} target={r.external ? '_blank' : undefined} rel={r.external ? 'noreferrer' : undefined}>
        <span class="body">
          <span class="name" data-col="name">{#if r.status}<StatusLozenge status={r.status} word={r.word} />{/if}<span class="text">{r.name}</span></span>
          {#if r.line}<span class="line t-secondary" data-col="why">{r.line}</span>{/if}
        </span>
        {#if r.figure !== undefined}<span class="fig t-data" data-col="figure">{r.figure}</span>{/if}
      </svelte:element>
    </li>
  {/each}
</svelte:element>

<style>
  .rows { display: grid; margin: 0; }
  li { border-bottom: 1px solid var(--border-subtle); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-3); align-items: baseline; padding: var(--size-2) var(--size-2); margin: 0 calc(-1 * var(--size-2)); border-radius: var(--radius-md); }
  a.row { cursor: pointer; }
  a.row:hover, a.row:focus-visible { background: var(--layer-hover); }
  a.row:hover .text { text-decoration: underline; text-underline-offset: 2px; text-decoration-thickness: 1px; }
  .body { display: grid; gap: 2px; min-width: 0; }
  .name { display: flex; align-items: center; gap: var(--size-2); font-weight: 500; min-width: 0; }
  .text { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .line { color: var(--fg-muted); overflow-wrap: anywhere; }
  .fig { text-align: right; }
</style>
