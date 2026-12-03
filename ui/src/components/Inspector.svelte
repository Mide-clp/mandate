<!--
  Inspector: the detail pane beside a list. A docked panel from 1280 (400 wide, 440 from 1536), a right sheet of
  400 under 1280, a full-screen sheet under 1024. Header: the entity kind (14/20 medium) and a Close control.
  Escape closes; focus returns to the row that opened it (the sheet through Bits Dialog, the panel through onclose).
  Props: open (bindable), kind, onclose, mode (auto | docked | sheet; docked keeps it a pane at every width, as a
  two-pane reading view does), width and wideWidth (the docked pane's width as a layout token: a bare name such as
  "evidence" reads var(--layout-evidence), a "--custom-property" reads that property, anything else is used as CSS;
  default layout.inspector, and layout.inspector-wide from 1536 when width is the default), closable (false keeps a
  pinned pane with no Close control), closeLabel, emptyText, emptyHint, children.
  Docked, it renders inside Screen's aside[data-region=inspector], which carries the Inspector landmark; Screen's
  column takes the pane's own width, so the token is the one place it is set.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { Dialog } from 'bits-ui';
  import Button from './Button.svelte';
  import { ui } from '../context/ui.svelte';
  let { open = $bindable(false), kind = 'Detail', onclose, mode = 'auto', width = 'inspector', wideWidth, closable = true, closeLabel = 'Close',
    emptyText = 'Nothing selected.', emptyHint = 'Select a row to see its detail here.', children }:
    { open?: boolean; kind?: string; onclose?: () => void; mode?: 'auto' | 'docked' | 'sheet'; width?: string; wideWidth?: string; closable?: boolean;
      closeLabel?: string; emptyText?: string; emptyHint?: string; children?: Snippet } = $props();
  /** A layout token name, a custom property or a CSS length, as a CSS value. */
  const measure = (v: string) => (v.startsWith('--') ? `var(${v})` : /^[a-z][a-z0-9-]*$/.test(v) ? `var(--layout-${v})` : v);
  const w = $derived(measure(width));
  const ww = $derived(measure(wideWidth ?? (width === 'inspector' ? 'inspector-wide' : width)));
  const wide = new MediaQuery('(width >= 1280px)');
  const desk = new MediaQuery('(width >= 1024px)');
  const docked = $derived(mode === 'docked' || (mode === 'auto' && wide.current));
  $effect(() => { ui.inspectorDocked = open && docked && mode === 'auto'; return () => { ui.inspectorDocked = false; }; });
  function close() { open = false; onclose?.(); }
  function keydown(e: KeyboardEvent) { if (e.key === 'Escape' && open && docked && closable) { e.stopPropagation(); close(); } }
</script>

{#if docked}
  {#if open}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="inspector docked" data-component="Inspector" data-inspector data-state="open" data-motion="enter exit" onkeydown={keydown} style:--insp-w={w} style:--insp-w-wide={ww}>
      <header class="head">
        <p class="t-body kind">{kind}</p>
        {#if closable}<Button variant="ghost" size="sm" glyph="x" iconOnly aria-label={closeLabel} onclick={close}>{closeLabel}</Button>{/if}
      </header>
      <div class="body">{#if children}{@render children()}{:else}<p class="t-body nothing">{emptyText}</p><p class="t-body hint">{emptyHint}</p>{/if}</div>
    </div>
  {/if}
{:else}
  <Dialog.Root bind:open onOpenChange={(v) => { if (!v) onclose?.(); }}>
    <Dialog.Portal>
      <Dialog.Overlay>
        {#snippet child({ props, open: isOpen })}{#if isOpen}<div {...props} class="scrim"></div>{/if}{/snippet}
      </Dialog.Overlay>
      <Dialog.Content>
        {#snippet child({ props, open: isOpen })}
          {#if isOpen}
            <div {...props} class="inspector sheet" class:full={!desk.current} data-component="Inspector" data-state="open" data-motion="enter exit" style:--insp-w={w}>
              <header class="head">
                <Dialog.Title class="t-body kind">{kind}</Dialog.Title>
                <Dialog.Close>
                  {#snippet child({ props: cp })}<Button {...cp} variant="ghost" size={desk.current ? 'sm' : 'lg'} glyph="x" iconOnly aria-label={closeLabel}>{closeLabel}</Button>{/snippet}
                </Dialog.Close>
              </header>
              <div class="body">{#if children}{@render children()}{:else}<p class="t-body nothing">{emptyText}</p><p class="t-body hint">{emptyHint}</p>{/if}</div>
            </div>
          {/if}
        {/snippet}
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
{/if}

<style>
  .inspector { background: var(--bg-surface, var(--bg-app)); display: flex; flex-direction: column; }
  .docked { position: sticky; top: var(--layout-topbar); height: calc(100dvh - var(--layout-topbar)); width: var(--insp-w, var(--layout-inspector)); max-width: 100%; flex: none; border-left: 1px solid var(--border-subtle); overflow-y: auto; z-index: var(--z-inspector); }
  @media (width >= 1536px) { .docked { width: var(--insp-w-wide, var(--layout-inspector-wide)); } }
  .sheet { position: fixed; top: 0; right: 0; bottom: 0; width: var(--insp-w, var(--layout-inspector)); max-width: 100vw; border-left: 1px solid var(--border-subtle); box-shadow: var(--shadow-dialog, none); overflow-y: auto; z-index: var(--z-dialog); outline: none; }
  .sheet.full { width: 100vw; height: 100dvh; border-left: 0; }
  .scrim { position: fixed; inset: 0; z-index: var(--z-dialog); animation: dim-in var(--motion-dim) var(--ease-enter) both; }
  .scrim::before { content: ""; position: absolute; inset: 0; background: var(--scrim); }
  .head { display: flex; align-items: center; justify-content: space-between; height: var(--layout-panel-head); padding: 0 var(--space-inset); border-bottom: 1px solid var(--border-subtle); flex: none; }
  .kind { margin: 0; color: var(--fg); font-weight: 500; }
  .body { padding: var(--space-inset); }
  .nothing { font-weight: 500; }
  .hint { color: var(--fg-muted); margin-top: var(--size-1); }
  .inspector[data-state="open"] { animation: panel-in var(--motion-enter) var(--ease-enter) both; }
</style>
