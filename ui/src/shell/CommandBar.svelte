<!--
  CommandBar (headers skill; shared by platform/ui, decision D23): Bits UI Command inside a Dialog, 560 wide at 12vh,
  opens at 0 ms and fades out over motion.exit. The console passes its groups (Go to, On a page, Actions, in its own
  words) and, optionally, an async search that returns hits (150 ms debounce, at least 2 characters, at most 8). Items
  match when every typed word starts a word of the item's trail or keywords; a group may ask to show only once
  something is typed. The BoardUI menu recipe: a card (radius.card, shadow.dialog), rows inset 6 px with
  radius.control and a filled hover; an item's keys print as quiet sans keycaps (Kbd), since showing keys is its job. The chosen item flashes the accent once while the bar closes; its action runs at once.
  Props: open (bindable), label (accessible name), placeholder, groups ({ id, heading, items, typedOnly? }[]),
  search ((q) => Promise<Item[]>), searchingLabel.
-->
<script lang="ts" module>
  export type CommandItem = { value: string; trail: string[]; keywords?: string[]; kbd?: string; run: () => void };
  export type CommandGroup = { id: string; heading: string; items: CommandItem[]; typedOnly?: boolean };
</script>

<script lang="ts">
  import { Command, Dialog } from 'bits-ui';
  import Kbd from '../components/Kbd.svelte';
  import Glyph from '../components/Glyph.svelte';
  import { ui } from '../context/ui.svelte';

  let { open = $bindable(false), label = 'Commands', placeholder = 'Search pages, or type an action', groups, search, searchingLabel = 'Searching' }: {
    open?: boolean; label?: string; placeholder?: string; groups: CommandGroup[]; search?: (q: string) => Promise<CommandItem[]>; searchingLabel?: string;
  } = $props();

  let q = $state('');
  let chosen = $state<string | null>(null);
  let hits = $state<CommandItem[]>([]);
  let searching = $state(false);
  const words = (s: string) => s.toLowerCase().split(/[\s·/]+/).filter(Boolean);
  const matches = (it: CommandItem) => {
    const tokens = words(q);
    if (!tokens.length) return true;
    const hay = [...it.trail, ...(it.keywords ?? [])].flatMap(words);
    return tokens.every((t) => hay.some((w) => w.startsWith(t)));
  };
  const shown = $derived(groups.map((g) => ({ ...g, items: g.typedOnly && !q.trim() ? [] : g.items.filter(matches) })).filter((g) => g.items.length));
  const none = $derived(!searching && !shown.length && !hits.length);

  $effect(() => { if (!open) { q = ''; chosen = null; hits = []; return; } return ui.block(); });
  $effect(() => {
    const term = q.trim();
    if (!search || term.length < 2) { hits = []; searching = false; return; }
    searching = true;
    let live = true;
    const t = setTimeout(() => {
      search(term).then((r) => { if (live) { hits = r.slice(0, 8); searching = false; } }, () => { if (live) { hits = []; searching = false; } });
    }, 150);
    return () => { live = false; clearTimeout(t); };
  });
  function choose(it: CommandItem) { chosen = it.value; open = false; it.run(); }
</script>

{#snippet item(it: CommandItem)}
  <Command.Item class="cmd-item t-body" value={it.value} keywords={[...it.trail, ...(it.keywords ?? [])]} data-chosen={chosen === it.value ? 'true' : undefined} onSelect={() => choose(it)}>
    <span class="lbl">{#each it.trail as t, i (i)}{#if i < it.trail.length - 1}<span class="sec">{t}</span><span class="sep" aria-hidden="true">/</span>{:else}{t}{/if}{/each}</span>{#if it.kbd}<Kbd keys={it.kbd} />{/if}
  </Command.Item>
{/snippet}

<Dialog.Root bind:open>
  <Dialog.Portal>
    <Dialog.Overlay class="cmd-scrim" />
    <Dialog.Content class="cmd" data-motion="exit" aria-label={label} data-component="CommandBar">
      <Dialog.Title class="sr-only">{label}</Dialog.Title>
      <Command.Root {label} loop vimBindings shouldFilter={false}>
        <Command.Input class="cmd-input t-body" {placeholder} bind:value={q} data-command-input />
        <Command.List class="cmd-list" tabindex={0}>
          <Command.Viewport>
            {#if searching && !hits.length}<div class="cmd-empty t-secondary" role="status"><Glyph name="loader-circle" class="spin" /> {searchingLabel}</div>{/if}
            {#if none}<div class="cmd-empty t-secondary" role="status">No matches for "{q}"</div>{/if}
            {#each shown as g (g.id)}
              <Command.Group value={g.id}>
                <Command.GroupHeading class="cmd-heading t-label">{g.heading}</Command.GroupHeading>
                <Command.GroupItems>{#each g.items as it (it.value)}{@render item(it)}{/each}</Command.GroupItems>
              </Command.Group>
            {/each}
            {#if hits.length}
              <Command.Group value="search">
                <Command.GroupHeading class="cmd-heading t-label">Search results</Command.GroupHeading>
                <Command.GroupItems>{#each hits as it (it.value)}{@render item(it)}{/each}</Command.GroupItems>
              </Command.Group>
            {/if}
          </Command.Viewport>
        </Command.List>
      </Command.Root>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<style>
  :global(.cmd-scrim) { position: fixed; inset: 0; z-index: var(--z-popover); }
  :global(.cmd) { position: fixed; z-index: var(--z-popover); left: 50%; top: 12vh; transform: translateX(-50%); width: min(560px, calc(100vw - 2 * var(--size-4))); border-radius: var(--radius-card, var(--radius-lg)); border: 1px solid var(--border-subtle); background: var(--bg-popover); box-shadow: var(--shadow-dialog, var(--shadow-ambient)); overflow: hidden; transition: opacity var(--motion-exit) var(--ease-exit); }
  :global(.cmd-input) { width: 100%; height: var(--size-12); padding: 0 var(--size-4); border-bottom: 1px solid var(--border-subtle); outline: none; font-size: var(--text-body); }
  :global(.cmd-input::placeholder) { color: var(--fg-muted); }
  :global(.cmd-list) { max-height: 296px; overflow-y: auto; padding: var(--size-1) 6px 6px; }
  :global(.cmd-heading) { position: sticky; top: 0; z-index: 1; height: var(--size-6); padding: var(--size-1) 10px; color: var(--fg-muted); background: var(--bg-popover); }
  :global(.cmd-item) { position: relative; display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); height: var(--row-nav); padding: 0 10px; border-radius: var(--radius-control, var(--radius-md)); cursor: pointer; }
  :global(.cmd-item[data-selected]) { background: var(--bg-element); }
  :global(.cmd-item[data-chosen="true"]) { background: var(--solid); color: var(--solid-contrast); animation: dim-in var(--motion-base) var(--ease-enter) both; }
  :global(.cmd-item .lbl) { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  :global(.cmd-item .sec) { color: var(--fg-muted); }
  :global(.cmd-item .sep) { margin: 0 var(--size-2); color: var(--fg-muted); }
  :global(.cmd-item[data-chosen="true"] .sec), :global(.cmd-item[data-chosen="true"] .sep) { color: inherit; }
  :global(.cmd-empty) { display: flex; align-items: center; gap: var(--size-2); padding: var(--size-3) 10px; color: var(--fg-muted); }
  :global(.cmd-empty .spin) { animation: spin var(--motion-spin) linear infinite; }
  @media (prefers-reduced-motion: reduce) { :global(.cmd-empty .spin) { animation: none; } }
</style>
