<!--
  NoteSelectBar: the Notifications page's selection bar (operator, 22 Oct 2026: "notification should be able to have
  multiple marks as read or mark as all as read"). While anything is selected it sits at the bottom of the list, stuck
  to the viewport (the Table's batch bar anatomy: a 1 px ink border, the popover ground, the ambient shadow): the count
  as "N selected" (or "All N matching selected" for Select all matching), then Mark read, Mark done, and Clear
  selection with its Esc key cap. A verb that has nothing to act on says why instead of hiding. The count is also
  said in a polite live region that is always in the page, so a screen reader hears "3 selected" as it changes and
  "Selection cleared" when it empties.
  Motion: the bar slides up 100 percent and fades in over 200 ms (note-bar-in, ease.enter) when it appears; under
  reduced motion it is simply there. Rows leave the list with rowOut, which the page owns.
  Hooks: [data-note-select-bar], [data-note-select-count], [data-bulk={read|done}], [data-note-select-live].
  Props: count, all (the count is every row matching the filters), pending (the verb in flight), noRead and noDone
  (why the verb has nothing to act on, or undefined), onread, ondone, onclear.
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import type { BulkAction } from './api';

  let { count, all = false, pending = null, noRead, noDone, onread, ondone, onclear }: {
    count: number; all?: boolean; pending?: BulkAction | null; noRead?: string; noDone?: string;
    onread: () => void; ondone: () => void; onclear: () => void;
  } = $props();

  const words = $derived(all ? `All ${count} matching selected` : `${count} selected`);
  // The live line: what the bar says, or that the selection emptied (said once, then quiet until the next selection).
  let had = false;
  const said = $derived.by(() => {
    if (count > 0) { had = true; return `${words}.`; }
    return had ? 'Selection cleared.' : '';
  });
</script>

<p class="sr-only" aria-live="polite" data-note-select-live>{said}</p>
{#if count > 0}
  <div class="bar" role="toolbar" aria-label="Selected notifications" data-note-select-bar data-component="NoteSelectBar">
    <span class="n t-secondary" data-note-select-count>{all ? 'All ' : ''}<span class="t-data num">{count}</span> {all ? 'matching selected' : 'selected'}</span>
    <span class="sep" aria-hidden="true"></span>
    <Button size="sm" variant="neutral" glyph="check" data-bulk="read" pending={pending === 'read'} pendingLabel="Marking..." unavailable={noRead} onclick={onread}>Mark read</Button>
    <Button size="sm" variant="neutral" data-bulk="done" pending={pending === 'done'} pendingLabel="Marking..." unavailable={noDone} onclick={ondone}>Mark done</Button>
    <span class="spacer"></span>
    <Button size="sm" variant="link" onclick={onclear}>Clear selection</Button>
    <kbd class="t-data key" aria-hidden="true">esc</kbd>
  </div>
{/if}

<style>
  .bar { position: sticky; bottom: var(--size-4); z-index: 3; display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); width: min(100%, 640px);
    min-height: var(--size-12); margin: var(--size-4) auto 0; padding: var(--size-1) var(--size-2) var(--size-1) var(--size-4);
    border: 1px solid var(--fg); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); }
  @media (prefers-reduced-motion: no-preference) { .bar { animation: note-bar-in 200ms var(--ease-enter) both; } }
  @keyframes -global-note-bar-in { from { opacity: 0; translate: 0 100%; } }
  .n { color: var(--fg); }
  .num { font-weight: 500; }
  .sep { width: 1px; height: var(--size-5); margin: 0 var(--size-1); background: var(--border-subtle); }
  .spacer { flex: 1; }
  .key { padding: 0 var(--size-1); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); color: var(--fg-muted); font-size: var(--text-micro); }
  @media (width < 1024px) { .key { display: none; } }
</style>
