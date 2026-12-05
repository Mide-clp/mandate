<!--
  ShortcutSheet (headers skill): a right overlay sheet 400 wide, title "Keyboard shortcuts", a filter field, the
  groups as micro-labels, each row label left and Kbd right (two keys joined by "or"). Built from the keyboard
  registry: the Navigate rows are the screens registry's G chords, the rest the shortcut catalogue, so every key the
  console answers is listed and nothing listed is dead. A key that works on another screen names it ("on Home") and
  reads muted while it is not listening here. Footer: the Single-key shortcuts switch and its one line. With single
  keys off, rows without a modifier render muted with "off" for screen readers.
  Props: open (bindable).
-->
<script lang="ts">
  import { Dialog } from 'bits-ui';
  import { shortcutRows, shortcuts, type ShortcutRow } from '#lib/nav/shortcuts.svelte';
  import { MOD } from '#lib/nav/kbd';
  import Kbd from '#lib/components/Kbd.svelte';
  import Button from '#lib/components/Button.svelte';
  import ShortcutsSwitch from './ShortcutsSwitch.svelte';
  let { open = $bindable(false) }: { open?: boolean } = $props();
  let filter = $state('');
  const all = shortcutRows;
  const groups = [...new Set(all.map((r) => r.group))];
  const rows = $derived(all.filter((r) => `${r.label} ${r.where ?? ''}`.toLowerCase().includes(filter.trim().toLowerCase())));
  const inert = (keys: string[]) => !shortcuts.enabled && keys.every((k) => !k.startsWith('mod+') && k !== 'esc' && k !== 'enter');
  /** A screen-specific key that is not listening on this page. */
  const elsewhere = (r: ShortcutRow) => !!r.where && !r.keys.some((k) => shortcuts.live(k));
  $effect(() => { if (!open) filter = ''; });
</script>

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="sheet-scrim" />
    <Dialog.Content class="sheet-panel" data-motion="enter exit">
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
                <li class="row" class:muted={inert(r.keys) || elsewhere(r)} data-off={inert(r.keys) ? '' : undefined}>
                  <span class="t-secondary lbl">{r.label}{#if inert(r.keys)}<span class="sr-only"> (off)</span>{/if}{#if r.where}<span class="t-caption where">{elsewhere(r) ? `on ${r.where}` : 'on this page'}</span>{/if}</span>
                  <span class="keys">{#each r.keys as k, i (k)}{#if i > 0}<span class="or t-caption">or</span>{/if}<Kbd keys={k} />{/each}</span>
                </li>
              {/each}
            </ul>
          </section>
        {/if}
      {/each}
      <footer class="foot">
        <ShortcutsSwitch />
        <p class="t-caption hint">When off, only shortcuts with {MOD} work.</p>
        <a class="guide t-secondary" href="/research/guide#words" onclick={() => (open = false)} data-guide-link>What does a word mean? Open the guide</a>
      </footer>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  :global(.sheet-scrim) { position: fixed; inset: 0; z-index: var(--z-dialog); animation: dim-in var(--motion-dim) var(--ease-enter) both; }
  :global(.sheet-scrim::before) { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0.2; }
  :global(.sheet-panel) { position: fixed; z-index: var(--z-dialog); top: 0; right: 0; bottom: 0; width: min(var(--layout-inspector), 100vw); overflow-y: auto; padding: 0 var(--space-inset) var(--space-inset); background: var(--bg-popover); border-left: 1px solid var(--border-subtle); box-shadow: var(--shadow-ambient); animation: panel-in var(--motion-enter) var(--ease-enter) both; }
  .head { display: flex; align-items: center; justify-content: space-between; height: var(--size-12); }
  .filter { width: 100%; height: var(--size-8); padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--bg-app); }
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
  .hint { color: var(--fg-muted); }
  .guide { color: var(--fg); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
</style>
