<!--
  SpendLine: what a deep dive spent against its budget: the figure (CostTip, eight digits on hover), a 2 px budget
  track filled to the share spent, and one line saying how much is left or what is not priced yet.
  Props: spent (decimal or null), budget (decimal or null), unpriced (count of sessions without a price).
-->
<script lang="ts">
  import { CostTip } from '#lib/components';
  import { formatUsd } from '#lib/money';
  import { plural } from './copy';
  import { who } from '#lib/mandate/me.svelte';
  let { spent, budget, unpriced = 0 }: { spent: string | number | null; budget: string | number | null; unpriced?: number } = $props();
  const share = $derived(spent !== null && budget ? Math.min(1, Number(spent) / Number(budget)) : 0);
</script>

<div class="spend" data-component="SpendLine">
  <CostTip cost={spent === null ? null : String(spent)} unpriced="Not priced yet" scope="this deep dive, every AI session" type="t-tile" />
  <span class="track" aria-hidden="true"><i style:scale="{share} 1"></i></span>
  <p class="t-secondary line">
    {#if budget}Budget {formatUsd(budget)}{#if spent !== null}, {formatUsd(Math.max(0, Number(budget) - Number(spent)))} left{/if}{:else if who.admin}No budget set{:else}What this deep dive spent{/if}{#if unpriced} · {plural(unpriced, 'AI session')} not priced yet{/if}
  </p>
</div>

<style>
  .spend { display: grid; gap: var(--size-2); padding-top: var(--size-2); }
  .track { position: relative; display: block; height: 2px; background: var(--budget-track); }
  .track i { position: absolute; inset: 0; background: var(--budget-fill-pace); transform-origin: left; }
  .line { margin: 0; color: var(--fg-muted); }
</style>
