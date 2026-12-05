<!--
  Inspector: the detail pane beside a list. A docked panel from 1280 (400 wide, 440 from 1536), a right sheet of
  400 under 1280, a full-screen sheet under 1024. Header: the entity kind as a micro-label and a Close control.
  Escape closes; focus returns to the row that opened it (the sheet through Bits Dialog, the panel through onclose).
  Props: open (bindable), kind, onclose, mode (auto | docked | sheet, for stories), children.
  Docked, it renders inside Screen's aside[data-region=inspector], which carries the Inspector landmark.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { Dialog } from 'bits-ui';
  import Button from './Button.svelte';
  import { inspectorFrame } from '#lib/shell/inspector.svelte';
  let { open = $bindable(false), kind = 'Detail', onclose, mode = 'auto', children }:
    { open?: boolean; kind?: string; onclose?: () => void; mode?: 'auto' | 'docked' | 'sheet'; children?: Snippet } = $props();
  const wide = new MediaQuery('(width >= 1280px)');
  const desk = new MediaQuery('(width >= 1024px)');
  const docked = $derived(mode === 'docked' || (mode === 'auto' && wide.current));
  $effect(() => { inspectorFrame.docked = open && docked && mode === 'auto'; return () => { inspectorFrame.docked = false; }; });
  function close() { open = false; onclose?.(); }
  function keydown(e: KeyboardEvent) { if (e.key === 'Escape' && open && docked) { e.stopPropagation(); close(); } }
</script>

{#if docked}
  {#if open}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="inspector docked" data-component="Inspector" data-inspector data-state="open" data-motion="enter exit" onkeydown={keydown}>
      <header class="head">
        <p class="t-label kind">{kind}</p>
        <Button variant="neutral" size="md" glyph="x" iconOnly aria-label="Close" onclick={close}>Close</Button>
      </header>
      <div class="body">{#if children}{@render children()}{:else}<p class="t-body nothing">Nothing selected.</p><p class="t-body hint">Select a row, or press J or K.</p>{/if}</div>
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
            <div {...props} class="inspector sheet" class:full={!desk.current} data-component="Inspector" data-state="open" data-motion="enter exit">
              <header class="head">
                <Dialog.Title class="t-label kind">{kind}</Dialog.Title>
                <Dialog.Close>
                  {#snippet child({ props: cp })}<Button {...cp} variant="neutral" size={desk.current ? 'md' : 'lg'} glyph="x" iconOnly aria-label="Close">Close</Button>{/snippet}
                </Dialog.Close>
              </header>
              <div class="body">{#if children}{@render children()}{:else}<p class="t-body nothing">Nothing selected.</p><p class="t-body hint">Select a row, or press J or K.</p>{/if}</div>
            </div>
          {/if}
        {/snippet}
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
{/if}

<style>
  .inspector { background: var(--bg-app); display: flex; flex-direction: column; }
  .docked { position: sticky; top: var(--layout-topbar); height: calc(100dvh - var(--layout-topbar)); width: var(--layout-inspector); flex: none; border-left: 1px solid var(--border-subtle); overflow-y: auto; z-index: var(--z-inspector); }
  @media (--bp-xwide) { .docked { width: var(--layout-inspector-wide); } }
  .sheet { position: fixed; top: 0; right: 0; bottom: 0; width: var(--layout-inspector); max-width: 100vw; border-left: 1px solid var(--border-subtle); overflow-y: auto; z-index: var(--z-dialog); outline: none; }
  .sheet.full { width: 100vw; height: 100dvh; border-left: 0; }
  .scrim { position: fixed; inset: 0; z-index: var(--z-dialog); animation: dim-in var(--motion-dim) var(--ease-enter) both; }
  .scrim::before { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0.4; }
  .head { display: flex; align-items: center; justify-content: space-between; height: 48px; padding: 0 var(--space-inset); border-bottom: 1px solid var(--border-subtle); flex: none; }
  .kind { color: var(--fg-muted); }
  .body { padding: var(--space-inset); }
  .nothing { font-weight: 500; }
  .hint { color: var(--fg-muted); margin-top: var(--size-1); }
  .inspector[data-state="open"] { animation: panel-in var(--motion-enter) var(--ease-enter) both; }
</style>
