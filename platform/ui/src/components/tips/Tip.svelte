<!--
  Tip: the tier 1 plain tooltip, on Bits UI Tooltip. One sentence, max 280 px, with a stem.
  Look: a light card surface (tooltip.bg, tooltip.border, shadow.dropdown, radius.control), 12/16 medium text.
  Keys (keys, or its alias kbd) print as a quiet keycap only when keys are on.
  Keys are on from the showKeys prop, else ui.showKeys. They are off by default.
  The timing is set on the one Tooltip.Provider (200 open, 300 warm, 0 close). Keyboard focus opens it at 0 ms.
  Props: text, keys (kbd is an alias), showKeys, side, trigger (a snippet that gets the trigger props to spread on
  your element), disabled.
  It must not hold required information. Its text must not be the same as the trigger label.
-->
<script lang="ts">
  import { Tooltip } from 'bits-ui';
  import type { Snippet } from 'svelte';
  import Kbd from '../Kbd.svelte';
  import { ui } from '../../context/ui.svelte';
  let { text, keys, kbd, showKeys, side = 'top', trigger, disabled = false }:
    { text: string; keys?: string; kbd?: string; showKeys?: boolean; side?: 'top' | 'bottom' | 'left' | 'right'; trigger: Snippet<[Record<string, unknown>]>; disabled?: boolean } = $props();
  const shownKeys = $derived((showKeys ?? ui.showKeys) ? (keys ?? kbd) : undefined);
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
            {#if shownKeys}<Kbd keys={shownKeys} muted />{/if}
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
  .tip { z-index: var(--z-tooltip); display: inline-flex; align-items: center; gap: var(--size-2); max-width: 280px; padding: 6px 10px; border: 1px solid var(--tooltip-border, transparent); border-radius: var(--radius-control, var(--radius-md)); background: var(--tooltip-bg); color: var(--tooltip-fg); box-shadow: var(--shadow-dropdown, none); font-weight: 500; }
  .tip-text { white-space: normal; }
  .tip-arrow { display: block; width: 10px; height: 5px; background: var(--tooltip-bg); clip-path: polygon(0 0, 100% 0, 50% 100%); }
  .tip[data-side="bottom"] .tip-arrow { transform: rotate(180deg); }
  .tip[data-side="left"] .tip-arrow { transform: rotate(-90deg); }
  .tip[data-side="right"] .tip-arrow { transform: rotate(90deg); }
  /* Tier 1 enter: opacity and a 4 px translate over motion.base. dialog-in has the translate only under no-preference. */
  .tip[data-state="delayed-open"] { animation: dialog-in var(--motion-base) var(--ease-enter) both; }
</style>
