<!--
  InfoPopover: the tier 3 popover, on Bits Popover.
  A click or Enter opens it at 0 ms. Hover opens it after 200 ms. It closes 300 ms after the pointer leaves.
  Look: bg.popover, a hairline, 12 px radius, no stem, max 360 px.
  It is also the touch form of a cost tooltip and of an aria-disabled reason.
  It is the only file that uses Popover.Root.
  Props: label (the accessible name of the trigger when it has no text), trigger (a snippet that gets the props), children.
-->
<script lang="ts">
  import { Popover } from 'bits-ui';
  import type { Snippet } from 'svelte';
  let { label, trigger, children }: { label?: string; trigger: Snippet<[Record<string, unknown>]>; children: Snippet } = $props();
  let open = $state(false);
</script>

<!-- Keep this on one line. Whitespace between the trigger and the portal prints a space after an inline trigger (a Term). -->
<Popover.Root bind:open><Popover.Trigger openOnHover openDelay={200} closeDelay={300} aria-label={label}>{#snippet child({ props })}{@render trigger(props)}{/snippet}</Popover.Trigger><Popover.Portal><Popover.Content side="bottom" align="start" sideOffset={6} collisionPadding={8} class="info-pop t-secondary" data-motion="exit">{@render children()}</Popover.Content></Popover.Portal></Popover.Root>

<style>
  :global(.info-pop) { z-index: var(--z-popover); max-width: 360px; padding: var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); color: var(--fg); transition: opacity var(--motion-fast) var(--ease-exit); }
</style>
