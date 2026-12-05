<!--
  ActionsBlock: what you can do with the asset, each verb with its state in words (the asset page's last question).
  One row per verb (Watch, Reject, Research this): the verb, where the asset stands on it ("Not watched yet",
  "Watching: on the price checks", "Researched Fri 9 Oct", "Waits for your sign-off"), and the button when the verb
  applies now. Under them the lists and the paper book (KeepTrack: Add to a list, Add to the book, and the lists it is
  on). The same verbs sit in the page header; this block is where their state is read.
  Props: rows ({ key, name, state, action? }), subject (for KeepTrack).
  Hooks: [data-component="ActionsBlock"], [data-verb-row={key}].
-->
<script lang="ts" module>
  import type { Action } from '#lib/components';
  export type VerbRow = { key: string; name: string; state: string; action?: Action; glyph?: 'eye' | 'ban' | 'flask-conical' };
</script>

<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import KeepTrack from './KeepTrack.svelte';
  let { rows, subject }: { rows: VerbRow[]; subject: { id: string; kind: string; chain: string | null; identifier: string | null; name: string | null } } = $props();
</script>

<div class="acts" data-component="ActionsBlock">
  <ul class="rows">
    {#each rows as r (r.key)}
      <li class="row" data-verb-row={r.key}>
        <div class="txt"><p class="t-secondary name">{r.name}</p><p class="t-caption state">{r.state}</p></div>
        {#if r.action}
          <Button size="sm" variant={r.action.variant === 'primary' ? 'primary' : 'neutral'} glyph={r.glyph} pending={r.action.pending} pendingLabel={r.action.pendingLabel}
            unavailable={r.action.unavailable} onclick={r.action.onclick}>{r.action.label}</Button>
        {/if}
      </li>
    {/each}
  </ul>
  <KeepTrack {subject} />
</div>

<style>
  .acts { display: grid; gap: var(--size-4); }
  .rows { display: grid; margin: 0; padding: 0; border-top: 1px solid var(--border-subtle); }
  .row { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); min-height: var(--size-12); padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .txt { display: grid; gap: 2px; min-width: 0; }
  .txt p { margin: 0; }
  .name { font-weight: 500; color: var(--fg); }
  .state { color: var(--fg-muted); }
</style>
