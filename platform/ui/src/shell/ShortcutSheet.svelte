<!--
  ShortcutSheet: a right overlay sheet, 400 wide, with the title "Keyboard shortcuts" and a filter field.
  The groups are micro-labels. Each row has its label on the left and Kbd on the right (two keys joined by "or").
  The app gives its own rows. Thus each key that it answers is in the list, and each key in the list works.
  A row with `where` names the screen where it works. It is muted while `live` says that it does not listen here.
  Rows with `off` are muted and say "off" to screen readers (single-key shortcuts that are off).
  The footer snippet holds a switch of the app or a glossary link.
  While open, it holds a shared dialog block.
  Props: open (bindable), rows ({ group, label, keys, where?, live?, off? }[]), footer (snippet).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Dialog } from 'bits-ui';
  import Kbd from '../components/Kbd.svelte';
  import Button from '../components/Button.svelte';
  import { ui } from '../context/ui.svelte';
  export type ShortcutRow = { group: string; label: string; keys: string[]; where?: string; live?: boolean; off?: boolean };
  let { open = $bindable(false), rows: all, footer }: { open?: boolean; rows: ShortcutRow[]; footer?: Snippet } = $props();
  let filter = $state('');
  const groups = $derived([...new Set(all.map((r) => r.group))]);
  const rows = $derived(all.filter((r) => `${r.label} ${r.where ?? ''}`.toLowerCase().includes(filter.trim().toLowerCase())));
  const elsewhere = (r: ShortcutRow) => !!r.where && r.live === false;
  $effect(() => { if (!open) { filter = ''; return; } return ui.block(); });
</script>

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="ui-sheet-scrim" />
    <Dialog.Content class="ui-sheet-panel" data-motion="enter exit" data-component="ShortcutSheet">
      <header class="head">
        <Dialog.Title class="t-heading">Keyboard shortcuts</Dialog.Title>
        <Dialog.Close>{#snippet child({ props })}<Button {...props} glyph="x" iconOnly aria-label="Close the shortcut sheet">Close</Button>{/snippet}</Dialog.Close>
      </header>
      <input class="filter t-body" type="search" aria-label="Filter shortcuts" placeholder="Filter shortcuts" bind:value={filter} />
      {#if !rows.length}<p class="t-secondary none">No shortcut matches "{filter}"</p>{/if}
      {#each groups as g (g)}
        {@const list = rows.filter((r) => r.group === g)}
        {#if list.length}
          <section class="group">
            <h3 class="t-label gl">{g}</h3>
            <ul>
              {#each list as r (r.label)}
                <li class="row" class:muted={r.off || elsewhere(r)} data-off={r.off ? '' : undefined}>
                  <span class="t-secondary lbl">{r.label}{#if r.off}<span class="sr-only"> (off)</span>{/if}{#if r.where}<span class="t-caption where">{elsewhere(r) ? `on ${r.where}` : 'on this page'}</span>{/if}</span>
                  <span class="keys">{#each r.keys as k, i (k)}{#if i > 0}<span class="or t-caption">or</span>{/if}<Kbd keys={k} />{/each}</span>
                </li>
              {/each}
            </ul>
          </section>
        {/if}
      {/each}
      {#if footer}<footer class="foot">{@render footer()}</footer>{/if}
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  :global(.ui-sheet-scrim) { position: fixed; inset: 0; z-index: var(--z-dialog); animation: dim-in var(--motion-dim) var(--ease-enter) both; }
  :global(.ui-sheet-scrim::before) { content: ""; position: absolute; inset: 0; background: var(--scrim); }
  :global(.ui-sheet-panel) { position: fixed; z-index: var(--z-dialog); top: 0; right: 0; bottom: 0; width: min(var(--layout-inspector), 100vw); overflow-y: auto; padding: 0 var(--space-inset) var(--space-inset); background: var(--bg-popover); border-left: 1px solid var(--border-subtle); box-shadow: var(--shadow-dialog, var(--shadow-ambient)); animation: panel-in var(--motion-enter) var(--ease-enter) both; }
  .head { display: flex; align-items: center; justify-content: space-between; height: var(--size-12); }
  .filter { width: 100%; height: var(--control-field, var(--size-8)); padding: 0 10px; border: 1px solid var(--border); border-radius: var(--radius-control, var(--radius-md)); background: var(--bg-surface, var(--bg-app)); box-shadow: var(--shadow-xs); }
  .filter::placeholder { color: var(--fg-muted); }
  .none { color: var(--fg-muted); margin-top: var(--size-3); }
  .group { margin-top: var(--size-4); }
  .gl { color: var(--fg-muted); margin-bottom: var(--size-1); }
  .row { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); min-height: var(--row-nav); border-bottom: 1px solid var(--border-subtle); }
  .row.muted { color: var(--fg-muted); }
  .keys { display: inline-flex; align-items: center; gap: var(--size-1); }
  .or { color: var(--fg-muted); }
  .lbl { display: grid; }
  .where { color: var(--fg-muted); }
  .foot { margin-top: var(--size-6); display: grid; gap: var(--size-2); }
</style>
