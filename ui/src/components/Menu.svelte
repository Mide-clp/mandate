<!--
  Menu: a dropdown of actions or destinations from a button, on Bits DropdownMenu. Its look comes from tokens.
  The keys are the keys of the APG menu button:
    Enter, Space or Down opens on the first item. Up opens on the last item.
    The arrows move. Home and End go to the ends. A letter goes to the next item that starts with it.
    Escape or Tab closes the menu, and focus goes back to the trigger.
  Each item is a title with an optional line of description below it.
  An item with href is a real link. Other items run onselect, and the menu closes.
  Separators and group headings divide long menus.
  Look: the popover surface, radius.card, shadow.dropdown and a hairline.
  Rows use radius.control, with the hover and focus face on bg.element.hover. A danger item uses fg.danger.
  The menu rises 4 px and fades in over 140 ms (menu-in). Reduced motion: it shows at once.
  Props: label (the trigger words and its accessible name), items, align (start or end), open (bindable),
  trigger (a snippet that gets the props to spread on your own button; it replaces the default neutral button),
  menuLabel (the accessible name of the list, default label).
-->
<script lang="ts" module>
  export type MenuEntry =
    | { title: string; description?: string; href?: string; onselect?: () => void; danger?: boolean; disabled?: boolean; key?: string }
    | { separator: true; key?: string }
    | { heading: string; key?: string };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { DropdownMenu } from 'bits-ui';

  let { label, items, align = 'start', open = $bindable(false), trigger, menuLabel }: {
    label: string; items: MenuEntry[]; align?: 'start' | 'end'; open?: boolean;
    trigger?: Snippet<[{ props: Record<string, unknown> }]>; menuLabel?: string;
  } = $props();
</script>

<DropdownMenu.Root bind:open>
  <DropdownMenu.Trigger>
    {#snippet child({ props })}
      {#if trigger}{@render trigger({ props })}{:else}
        <button type="button" class="pl-menu-trigger" data-component="Menu" {...props}>
          <span>{label}</span>
          <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4 6l4 4 4-4" /></svg>
        </button>
      {/if}
    {/snippet}
  </DropdownMenu.Trigger>
  <DropdownMenu.Portal>
    <DropdownMenu.Content class="pl-menu" {align} sideOffset={6} aria-label={menuLabel ?? label}>
      {#each items as it, i (it.key ?? i)}
        {#if 'separator' in it}
          <DropdownMenu.Separator class="pl-menu-sep" />
        {:else if 'heading' in it}
          <div class="pl-menu-heading" role="presentation">{it.heading}</div>
        {:else if it.href && !it.disabled}
          <DropdownMenu.Item textValue={it.title}>
            {#snippet child({ props })}
              <a {...props} href={it.href} class="pl-menu-item" data-danger={it.danger ? 'true' : undefined}>
                <span class="pl-menu-title">{it.title}</span>
                {#if it.description}<span class="pl-menu-desc">{it.description}</span>{/if}
              </a>
            {/snippet}
          </DropdownMenu.Item>
        {:else}
          <DropdownMenu.Item class="pl-menu-item" textValue={it.title} disabled={it.disabled} onSelect={() => it.onselect?.()}
            data-danger={it.danger ? 'true' : undefined}>
            <span class="pl-menu-title">{it.title}</span>
            {#if it.description}<span class="pl-menu-desc">{it.description}</span>{/if}
          </DropdownMenu.Item>
        {/if}
      {/each}
    </DropdownMenu.Content>
  </DropdownMenu.Portal>
</DropdownMenu.Root>

<style>
  .pl-menu-trigger { display: inline-flex; align-items: center; gap: 6px; height: var(--control-sm); padding: 0 10px; border: 1px solid var(--btn-border); border-radius: var(--radius-control-sm, var(--radius-control, var(--radius-md)));
    background: var(--bg-surface, var(--bg-app)); color: var(--fg); box-shadow: var(--shadow-xs); font: inherit; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); cursor: pointer; }
  @media (hover: hover) { .pl-menu-trigger:hover { background: var(--btn-neutral-fill); border-color: var(--border-hover); } }
  .pl-menu-trigger:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .pl-menu-trigger[data-state='open'] { background: var(--bg-element); border-color: var(--border-hover); box-shadow: none; }
  .pl-menu-trigger svg { width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; color: var(--fg-muted); }

  :global(.pl-menu) { z-index: var(--z-popover); min-width: 200px; max-width: min(360px, calc(100vw - 2 * var(--space-gutter, 16px))); max-height: var(--bits-dropdown-menu-content-available-height, 70dvh); overflow: auto;
    padding: 6px; background: var(--bg-popover); color: var(--fg); border: 1px solid var(--border-subtle); border-radius: var(--radius-card, var(--radius-lg)); box-shadow: var(--shadow-dropdown, var(--shadow-ambient)); outline: none; }
  :global(.pl-menu-item) { display: flex; flex-direction: column; gap: 2px; width: 100%; padding: var(--size-2) 10px; border-radius: var(--radius-control, var(--radius-md)); color: var(--fg); text-decoration: none; text-align: left; cursor: pointer; outline: none; }
  :global(.pl-menu-item[data-highlighted]) { background: var(--bg-element-hover); }
  :global(.pl-menu-item[data-disabled]) { color: var(--fg-muted); cursor: default; }
  :global(.pl-menu-item[data-danger='true']) { color: var(--fg-danger); }
  :global(.pl-menu-title) { font-size: var(--text-body); line-height: var(--text-body-lh); font-weight: 500; }
  :global(.pl-menu-desc) { font-size: var(--text-secondary); line-height: var(--text-secondary-lh); color: var(--fg-muted); }
  :global(.pl-menu-heading) { padding: var(--size-2) 10px var(--size-1); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); color: var(--fg-muted); }
  :global(.pl-menu-sep) { height: 1px; margin: 6px 0; background: var(--border-subtle); }
  @media (prefers-reduced-motion: no-preference) {
    :global(.pl-menu[data-state='open']) { animation: menu-in 140ms var(--ease-enter) both; }
  }
  @keyframes -global-menu-in { from { opacity: 0; translate: 0 -4px; } to { opacity: 1; translate: 0 0; } }
</style>
