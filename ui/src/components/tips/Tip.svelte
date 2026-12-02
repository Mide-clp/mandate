<!--
  Tip: tier 1 plain tooltip on Bits UI Tooltip. One sentence, max 280 px, optional Kbd, a stem.
  Timing lives on the one Tooltip.Provider in +layout.svelte (200 open, 300 warm, 0 close); keyboard focus opens at 0 ms.
  Props: text, kbd, side, trigger (snippet receiving the trigger props to spread on your element).
  Never holds required information and never equals the trigger's label (tooltips skill).
-->
<script lang="ts">
  import { Tooltip } from 'bits-ui';
  import type { Snippet } from 'svelte';
  import Kbd from '../Kbd.svelte';
  let { text, kbd, side = 'top', trigger, disabled = false }:
    { text: string; kbd?: string; side?: 'top' | 'bottom' | 'left' | 'right'; trigger: Snippet<[Record<string, unknown>]>; disabled?: boolean } = $props();
</script>

<Tooltip.Root {disabled}>
  <Tooltip.Trigger>
    {#snippet child({ props })}
      {@render trigger(props)}
    {/snippet}
  </Tooltip.Trigger>
  <Tooltip.Portal>
    <Tooltip.Content {side} sideOffset={6} collisionPadding={8}>
      {#snippet child({ props, open })}
        {#if open}
          <div {...props} class="tip t-caption" data-component="Tip" data-motion="enter">
            <span class="tip-text">{text}</span>
            {#if kbd}<Kbd keys={kbd} muted />{/if}
            <Tooltip.Arrow width={8} height={4}>
              {#snippet child({ props: ap })}<span {...ap} class="tip-arrow" aria-hidden="true"></span>{/snippet}
            </Tooltip.Arrow>
          </div>
        {/if}
      {/snippet}
    </Tooltip.Content>
  </Tooltip.Portal>
</Tooltip.Root>

<style>
  .tip { z-index: var(--z-tooltip); display: inline-flex; align-items: center; gap: var(--size-2); max-width: 280px; padding: var(--size-1) var(--size-2); border-radius: var(--radius-md); background: var(--tooltip-bg); color: var(--tooltip-fg); }
  .tip-text { white-space: normal; }
  .tip-arrow { display: block; width: 8px; height: 4px; background: var(--tooltip-bg); clip-path: polygon(0 0, 100% 0, 50% 100%); }
  .tip[data-side="bottom"] .tip-arrow { transform: rotate(180deg); }
  .tip[data-side="left"] .tip-arrow { transform: rotate(-90deg); }
  .tip[data-side="right"] .tip-arrow { transform: rotate(90deg); }
  /* Tier 1 enter: opacity plus 4 px translate over motion.base (dialog-in carries the translate only under no-preference). */
  .tip[data-state="delayed-open"] { animation: dialog-in var(--motion-base) var(--ease-enter) both; }
</style>
