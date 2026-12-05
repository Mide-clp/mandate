<!--
  SpendBlock: the two Home spend numbers in their own block (cost ledger skill "The two Home numbers"), read from
  GET /api/money/home and never summed here. Line 1 `Spent today $x of $y budget`, then `, plus n unpriced calls`
  and `, estimated` as the last clause; line 2 `Reported by providers $z, checked n min ago` or `Reported by
  providers: none yet`; a third line `Off by $d, see Money` only when the API's delta is beyond a cent. 24 px lines.
  Props: money (MoneyHome).
  Hooks: section[data-block="spend"] (no heading: each sentence names itself), [data-rows] > [data-line].
-->
<script lang="ts">
  import type { MoneyHome } from '#lib/api';
  import { formatUsd } from '#lib/money';
  import { freshness, ageText } from '#lib/shell/freshness.svelte';
  import CostTip from './tips/CostTip.svelte';
  import { flashOnChange } from '#lib/motion/flash';
  /** meter: a 4 px budget bar under the first line, the fill at spent over budget, clamped at full. */
  let { money: m, meter = false }: { money: MoneyHome; meter?: boolean } = $props();
  const used = $derived(Number(m.budget_today) > 0 ? Math.min(1, Number(m.spent_today) / Number(m.budget_today)) : 0);
  const today = $derived(new Date(freshness.now).toISOString().slice(0, 10));
  const checked = $derived(m.checked_at ? ageText(Math.max(0, freshness.now - Date.parse(m.checked_at))) : null);
  const off = $derived(m.delta !== null && m.delta !== undefined && Math.abs(Number(m.delta)) > 0.01);
  const reportMethod = $derived(`${m.reported_covers.length ? m.reported_covers.join(', ') : 'No provider'} reported for UTC day ${today}`);
</script>

<section class="spend" data-block="spend" data-component="SpendBlock" aria-label="Spend today">
  <ul data-rows>
    <li class="t-body line" data-line="spent">
      Spent today <span class="fig signal" use:flashOnChange={m.spent_today}><CostTip cost={m.spent_today} scope={`UTC day ${today}`} type="t-body" /></span> of {formatUsd(m.budget_today)} budget{m.unpriced_calls_today > 0 ? `, plus ${m.unpriced_calls_today} unpriced call${m.unpriced_calls_today === 1 ? '' : 's'}` : ''}{m.estimated ? ', estimated' : ''}
    </li>
    {#if meter}<li class="bar" aria-hidden="true"><i style:width={`${used * 100}%`}></i></li>{/if}
    <li class="t-body line" data-line="reported" data-mask>
      {#if m.reported_today !== null && m.reported_today !== undefined}
        Reported by providers <span class="fig signal" use:flashOnChange={m.reported_today}><CostTip cost={m.reported_today} kind="reported" method={reportMethod} type="t-body" /></span>{checked ? `, checked ${checked}` : ''}
      {:else}Reported by providers: none yet{/if}
    </li>
    {#if off}<li class="t-body line" data-line="off">Off by {formatUsd(String(m.delta).replace(/^-/, ''))}, see Money</li>{/if}
  </ul>
</section>

<style>
  .fig { display: inline-block; }
  ul { margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .bar { position: relative; height: 4px; margin: 6px 0 8px; background: var(--border-subtle); }
  .bar i { position: absolute; inset: 0 auto 0 0; background: var(--fg); }
  .line { display: block; min-height: var(--size-6); padding-block: 2px; }
  @media (--bp-desk) { .line { height: var(--size-6); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; } }
</style>
