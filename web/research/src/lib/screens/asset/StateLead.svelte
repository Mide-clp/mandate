<!--
  StateLead: the first thing the Overview says, which changes with the asset's state (the asset page redesign, taken
  from Direction C). Held: what you hold and the position thesis in one line. Watchlist: since when, at what price,
  and the move since. Idea: the screen rating and the one call to action, Research this, with its cost. Passed: why,
  and Send back when it can go back. The sentence parts are figures the page already read; the call to action is the
  page's own Action, so it asks first like every other verb.
  Props: lead ('held' | 'watchlist' | 'idea' | 'passed'), lines (the sentences for that state, built by the page from
  served figures), action (Action | null), tone ('danger' | 'warn' | 'ok' | 'neutral').
  Hooks: [data-component="StateLead"], [data-lead={lead}].
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import type { Action } from '#lib/components';
  import type { Lead } from './words';

  let { lead, title, lines, action = null, tone = 'neutral' }: { lead: Lead; title: string; lines: string[]; action?: Action | null; tone?: 'danger' | 'warn' | 'ok' | 'neutral' } = $props();
</script>

<div class="sl" data-component="StateLead" data-lead={lead} data-tone={tone}>
  <div class="txt">
    <p class="t-label k">{title}</p>
    {#each lines as l, i (i)}<p class="t-body line">{l}</p>{/each}
  </div>
  {#if action}
    <Button variant={action.variant === 'primary' ? 'primary' : 'neutral'} pending={action.pending} pendingLabel={action.pendingLabel} unavailable={action.unavailable} onclick={action.onclick}>{action.label}</Button>
  {/if}
</div>

<style>
  .sl { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-3) var(--size-6); padding: var(--size-4); border-radius: var(--radius-lg); background: var(--bg-subtle); border-left: 3px solid var(--border-strong); }
  .sl[data-tone="danger"] { background: var(--bg-danger-subtle); border-left-color: var(--fg-danger); }
  .sl[data-tone="warn"] { background: var(--bg-warning-subtle); border-left-color: var(--fg-warning); }
  .sl[data-tone="ok"] { border-left-color: var(--fg-success); }
  .txt { display: grid; gap: var(--size-1); min-width: 0; flex: 1 1 22rem; }
  .k { margin: 0; color: var(--fg-muted); }
  .line { margin: 0; text-wrap: pretty; }
</style>
