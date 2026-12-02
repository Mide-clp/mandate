<!--
  InfoPopover: tier 3 popover on Bits Popover (tooltips skill). Click or Enter opens at 0 ms; hover opens after 200 ms
  and closes 300 ms after leaving. bg.popover, hairline, 12 px radius, no stem, max 360 px. Also the touch form of a
  cost tooltip and of an aria-disabled reason. The only file that uses Popover.Root.
  Props: label (accessible name of the trigger when it has no text), trigger (snippet receiving the props), children.
-->
<script lang="ts">
  import { Popover } from 'bits-ui';
  import type { Snippet } from 'svelte';
  let { label, trigger, children }: { label?: string; trigger: Snippet<[Record<string, unknown>]>; children: Snippet } = $props();
  let open = $state(false);
</script>

<!-- One line: whitespace between the trigger and the portal would print a space after an inline trigger (a Term). -->
<Popover.Root bind:open><Popover.Trigger openOnHover openDelay={200} closeDelay={300} aria-label={label}>{#snippet child({ props })}{@render trigger(props)}{/snippet}</Popover.Trigger><Popover.Portal><Popover.Content side="bottom" align="start" sideOffset={6} collisionPadding={8} class="info-pop t-secondary" data-motion="exit">{@render children()}</Popover.Content></Popover.Portal></Popover.Root>

<style>
  :global(.info-pop) { z-index: var(--z-popover); max-width: 360px; padding: var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-lg); background: var(--bg-popover); box-shadow: var(--shadow-ambient); color: var(--fg); transition: opacity var(--motion-fast) var(--ease-exit); }
</style>
