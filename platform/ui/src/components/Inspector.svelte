<!--
  Inspector: the detail pane next to a list.
  From 1280: a docked panel (400 wide; 440 from 1536). Below 1280: a right sheet, 400 wide.
  Below 1024: a full-screen sheet.
  Header: the entity kind (14/20 medium) and a Close control.
  Escape closes it. Focus goes back to the row that opened it (the sheet through Bits Dialog, the panel through onclose).
  Props: open (bindable), kind, onclose, mode, width, wideWidth, closable, closeLabel, emptyText, emptyHint, children,
  variant, sheet.
  mode: auto | docked | sheet. docked keeps a pane at all widths, as in a two-pane reading view.
  width and wideWidth: the width of the docked pane as a layout token.
    A bare name such as "evidence" reads var(--layout-evidence).
    A "--custom-property" reads that property. Other values are used as CSS.
    Default: layout.inspector, and layout.inspector-wide from 1536 when width is the default.
  closable: false keeps a pinned pane with no Close control.
  variant:
    'pane' (default): the panel above, flush with the page, with a hairline on its leading edge.
    'card': a sticky floating card at the same width, inset from the top bar and the page edge.
      It uses bg.surface, radius.card and shadow.card, with no hairline against the page.
      Below 1280, the right sheet floats in the same way (shadow.dialog).
  sheet: the form below 1024.
    'side' (default): the full-screen sheet.
    'bottom': a bottom sheet of layout.sheet-bottom (56dvh by default), with rounded top corners and a grab handle.
      It is above an app tab bar (its bottom is var(--tabbar-height, 0px)).
      Escape and the close control close it, and focus goes back to the opener, as with the side sheet.
      It rises from below over motion.toast (sheet-rise). Reduced motion: it shows at once.
  Hooks: [data-component="Inspector"][data-variant][data-sheet], [data-inspector-handle].
  When docked, it renders inside the aside[data-region=inspector] of Screen. That aside has the Inspector landmark.
  The Screen column uses the width of the pane, so the token is the one place that sets the width.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import { Dialog } from 'bits-ui';
  import Button from './Button.svelte';
  import { ui } from '../context/ui.svelte';
  let { open = $bindable(false), kind = 'Detail', onclose, mode = 'auto', width = 'inspector', wideWidth, closable = true, closeLabel = 'Close',
    emptyText = 'Nothing selected.', emptyHint = 'Select a row to see its detail here.', variant = 'pane', sheet = 'side', children }:
    { open?: boolean; kind?: string; onclose?: () => void; mode?: 'auto' | 'docked' | 'sheet'; width?: string; wideWidth?: string; closable?: boolean;
      closeLabel?: string; emptyText?: string; emptyHint?: string;
      /** pane: flush with the page, with a hairline. card: a floating card. */
      variant?: 'pane' | 'card';
      /** The form below 1024: side (full screen) or bottom (a bottom sheet above the tab bar). */
      sheet?: 'side' | 'bottom'; children?: Snippet } = $props();
  /** Converts a layout token name, a custom property or a CSS length to a CSS value. */
  const measure = (v: string) => (v.startsWith('--') ? `var(${v})` : /^[a-z][a-z0-9-]*$/.test(v) ? `var(--layout-${v})` : v);
  const w = $derived(measure(width));
  const ww = $derived(measure(wideWidth ?? (width === 'inspector' ? 'inspector-wide' : width)));
  const wide = new MediaQuery('(width >= 1280px)');
  const desk = new MediaQuery('(width >= 1024px)');
  const docked = $derived(mode === 'docked' || (mode === 'auto' && wide.current));
  const bottom = $derived(sheet === 'bottom' && !desk.current);
  $effect(() => { ui.inspectorDocked = open && docked && mode === 'auto'; return () => { ui.inspectorDocked = false; }; });
  function close() { open = false; onclose?.(); }
  function keydown(e: KeyboardEvent) { if (e.key === 'Escape' && open && docked && closable) { e.stopPropagation(); close(); } }
</script>

{#if docked}
  {#if open}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="inspector docked" class:card={variant === 'card'} data-component="Inspector" data-variant={variant} data-inspector data-state="open" data-motion="enter exit" onkeydown={keydown} style:--insp-w={w} style:--insp-w-wide={ww}>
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
            <div {...props} class="inspector sheet" class:full={!desk.current && !bottom} class:bottom class:card={variant === 'card' && desk.current}
              data-component="Inspector" data-variant={variant} data-sheet={bottom ? 'bottom' : 'side'} data-state="open" data-motion="enter exit" style:--insp-w={w}>
              {#if bottom}<div class="handle" data-inspector-handle aria-hidden="true"></div>{/if}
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
  /* The card: floats inside the page at the same width, with no hairline against the page. */
  .docked.card { --insp-gap: var(--size-3); top: calc(var(--layout-topbar) + var(--insp-gap)); height: calc(100dvh - var(--layout-topbar) - 2 * var(--insp-gap));
    margin: var(--insp-gap) var(--insp-gap) var(--insp-gap) 0; border-left: 0; border-radius: var(--radius-card); box-shadow: var(--shadow-card); }
  .sheet.card { top: var(--size-3); right: var(--size-3); bottom: var(--size-3); max-width: calc(100vw - 2 * var(--size-3)); border-left: 0; border-radius: var(--radius-card); }
  /* The bottom sheet: above the tab bar of the app, with rounded top corners and a grab handle. */
  .sheet.bottom { top: auto; left: 0; right: 0; bottom: var(--tabbar-height, 0px); width: auto; max-width: none; height: var(--layout-sheet-bottom); max-height: calc(100dvh - var(--tabbar-height, 0px) - var(--layout-topbar));
    border-left: 0; border-radius: var(--radius-card) var(--radius-card) 0 0; overflow: hidden; }
  .sheet.bottom .head { height: auto; min-height: var(--layout-panel-head); padding-block: 0; }
  .sheet.bottom .body { flex: 1; min-height: 0; overflow-y: auto; overscroll-behavior: contain; }
  .handle { flex: none; align-self: center; width: 36px; height: 4px; margin-top: var(--size-2); border-radius: var(--radius-pill); background: var(--border-subtle); }
  .inspector.bottom[data-state="open"] { animation: none; }
  @media (prefers-reduced-motion: no-preference) { .inspector.bottom[data-state="open"] { animation: sheet-rise var(--motion-toast) var(--ease-enter) both; } }
  @keyframes -global-sheet-rise { from { translate: 0 100%; } to { translate: none; } }
</style>
