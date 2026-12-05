<!--
  ActionsPanel: what you can do, each verb once (the asset page redesign, section 8; the header no longer repeats
  them). One row per verb: what it does, where the asset stands on it, what it costs ("about $0.18 from today's AI
  budget", "No cost"), and its button when it applies now. Every button asks first (the page's ConfirmDialog). Under
  the rows, the page passes the rest of the section as children: the lists and the book, the history, the research
  cost, the data gaps and the identity.
  Props: rows (ActionRow[]), children (snippet).
  Hooks: [data-component="ActionsPanel"], [data-verb-row={key}], [data-cost].
-->
<script lang="ts" module>
  import type { Action } from '#lib/components';
  export type ActionRow = { key: string; name: string; state: string; cost?: string; action?: Action; glyph?: 'eye' | 'ban' | 'flask-conical' | 'arrow-up-right' | 'circle-x' | 'rotate-cw' };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import Button from '#lib/components/Button.svelte';
  let { rows, children }: { rows: ActionRow[]; children?: Snippet } = $props();
</script>

<div class="ap" data-component="ActionsPanel">
  <ul class="rows">
    {#each rows as r (r.key)}
      <li class="row" data-verb-row={r.key}>
        <div class="txt">
          <p class="t-secondary name">{r.name}</p>
          <p class="t-caption state">{r.state}</p>
          {#if r.cost}<p class="t-caption cost" data-cost>{r.cost}</p>{/if}
        </div>
        {#if r.action}
          <Button size="sm" variant={r.action.variant === 'primary' ? 'primary' : 'neutral'} glyph={r.glyph} pending={r.action.pending} pendingLabel={r.action.pendingLabel}
            unavailable={r.action.unavailable} onclick={r.action.onclick}>{r.action.label}</Button>
        {/if}
      </li>
    {/each}
  </ul>
  {#if children}<div class="rest">{@render children()}</div>{/if}
</div>

<style>
  .ap { display: grid; gap: var(--size-6); min-width: 0; }
  .rows { display: grid; margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .row { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); min-height: var(--size-12); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  .txt { display: grid; gap: 2px; min-width: 0; }
  .txt p { margin: 0; }
  .name { font-weight: 500; color: var(--fg); }
  .state, .cost { color: var(--fg-muted); }
  .cost { font-family: var(--font-mono); }
  .rest { display: grid; gap: var(--size-6); min-width: 0; }
</style>
