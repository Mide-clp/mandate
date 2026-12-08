<!-- copy-lint-ignore-file: a trading desk part (paper trades, AI cost) that no Long Tail app renders yet. -->
<!--
  CostTip: use it for each rendered cost figure. The figure follows the copy rules on screen (formatUsd).
  The tier 1 tooltip is the audit view. It prints what the ledger stores, to eight fractional digits.
  It does not calculate a sum.
  On a touch device, the same lines open as an InfoPopover on tap.
  Props: cost (an aggregate object, an 8-digit decimal string, or a formatted figure), kind (aggregate |
  reported), provider (anthropic | deepseek | google | mixed), scope (fallback scope line, for example "UTC day 2026-10-09"),
  method (the reported method line), unpriced (the word printed when the figure is unknown), type (the type class of
  the figure: t-data in cells and sentences, t-tile on a counter tile, t-body in a spend line), and any data attribute.
-->
<script lang="ts">
  import { Tooltip } from 'bits-ui';
  import { MediaQuery } from 'svelte/reactivity';
  import type { CostValue } from '../types';
  import { formatUsd, usd8, isFormatted } from '../../context/money';
  import InfoPopover from './InfoPopover.svelte';

  let { cost, kind = 'aggregate', provider = 'mixed', scope, method, unpriced = 'unpriced', type = 't-data', ...rest }: {
    cost: CostValue | null | undefined; kind?: 'aggregate' | 'reported'; provider?: string; scope?: string; method?: string; unpriced?: string;
    type?: 't-data' | 't-tile' | 't-body';
    [k: `data-${string}`]: unknown;
  } = $props();

  const touch = new MediaQuery('(hover: none) and (pointer: coarse)', false);
  const agg = $derived(cost && typeof cost === 'object' ? cost : null);
  const raw = $derived(agg ? agg.cost_usd : typeof cost === 'string' ? cost : null);
  const known = $derived(raw !== null && raw !== undefined && raw !== '');
  const shown = $derived(!known ? unpriced : isFormatted(raw!) ? raw!.trim() : formatUsd(raw!));
  const exact = $derived(!known ? null : usd8(isFormatted(raw!) ? raw!.replace(/^<?\$/, '') : raw!));
  const lines = $derived.by(() => {
    if (!known) return [kind === 'reported' ? 'The AI company\'s own figure is not in yet; it usually lands about 5 min later' : `Not priced: ${agg?.scope ?? 'no AI call priced yet'}`];
    if (kind === 'reported') return ['From the AI company\'s bill', exact!, method ?? 'The AI companies\' own figures for this UTC day, added up'];
    const out = ['Our count', exact!];
    if (agg?.calls !== undefined) out.push(`${agg.calls} AI ${agg.calls === 1 ? 'call' : 'calls'} added up, priced when each ran, rounded only at the end`);
    const sc = agg?.scope ?? scope;
    if (sc) out.push(sc);
    if (agg?.unpriced_calls) out.push(`${agg.unpriced_calls} ${agg.unpriced_calls === 1 ? 'call has' : 'calls have'} no price yet and are not counted`);
    const v = agg?.price_table_versions ?? [];
    if (v.length) out.push(`${v.length > 1 ? 'Price tables' : 'Price table'} ${v.join(', ')}`);
    return out;
  });
</script>

{#snippet figure(props: Record<string, unknown>)}
  <!-- The exact figure and its basis are in the tooltip. Thus the amount takes focus, so the keyboard can open it
       (WCAG 1.4.13, 2.1.1). It reads as a number in a sentence, not as a control. Thus it stays a data element. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <data {...rest} {...props} class="{type} cost" data-component="CostTip" data-cost-tip={kind} data-provider={agg?.provider ?? provider} value={raw ?? ''} tabindex="0">{shown}</data>
{/snippet}
{#snippet body()}
  {#each lines as l, i (i)}<span class="ln" class:t-label={i === 0 && known} class:t-caption={!(i === 0 && known)} class:num={i === 1 && known}>{l}</span>{/each}
{/snippet}

{#if touch.current}<InfoPopover label={`Cost ${shown}`}>{#snippet trigger(p)}{@render figure(p)}{/snippet}<span class="pop">{@render body()}</span></InfoPopover>{:else}<Tooltip.Root><Tooltip.Trigger>{#snippet child({ props })}{@render figure(props)}{/snippet}</Tooltip.Trigger><Tooltip.Portal><Tooltip.Content side="top" sideOffset={6} collisionPadding={8}>{#snippet child({ props, open })}{#if open}<div {...props} class="tip cost-tip" data-component="Tip" data-motion="enter">{@render body()}</div>{/if}{/snippet}</Tooltip.Content></Tooltip.Portal></Tooltip.Root>{/if}

<style>
  .cost { color: inherit; white-space: nowrap; outline-offset: 2px; }
  .tip { z-index: var(--z-tooltip); display: grid; max-width: 280px; padding: var(--size-1) var(--size-2); border-radius: var(--radius-md); background: var(--tooltip-bg); color: var(--tooltip-fg); }
  .tip .t-label { color: var(--tooltip-fg-muted); }
  .tip[data-state="delayed-open"] { animation: dialog-in var(--motion-base) var(--ease-enter) both; }
  .pop { display: grid; }
  .ln { display: block; }
  .pop .t-label { color: var(--fg-muted); }
</style>
