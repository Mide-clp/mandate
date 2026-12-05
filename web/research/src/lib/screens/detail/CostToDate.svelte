<!--
  CostToDate: what this asset has cost so far, our count. The figure is a CostTip (eight digits on hover); the line
  under it says what spent it and how much is not priced yet. Reads GET /api/subjects/{id}/cost; against a core that
  predates it, falls back to the deep dives' and the report session's own sums and says so.
  Props: cost (SubjectCost or null), fallback (decimal string or null), dives (count), name, pending.
-->
<script lang="ts">
  import { CostTip, Skeleton } from '#lib/components';
  import { formatUsd } from '#lib/money';
  import { plural } from './copy';
  import type { SubjectCost } from './api';
  let { cost, fallback, dives, name, pending, ran = true }: { cost: SubjectCost | null | undefined; fallback: string | null; dives: number; name: string; pending: boolean; ran?: boolean } = $props();
</script>

<div class="cost" data-component="CostToDate">
  {#if cost}
    <CostTip cost={{ cost_usd: cost.cost_usd, calls: cost.calls, unpriced_calls: cost.unpriced_calls, scope: `${name}, every call` }} type="t-tile" />
    <p class="t-secondary line">{plural(cost.sessions, 'AI session')} · {plural(cost.deep_dives, 'deep dive')}{cost.unpriced_calls ? ` · ${plural(cost.unpriced_calls, 'call')} not priced yet, about ${formatUsd(cost.estimated_unpriced_usd)} by the AI's own estimate` : ''}</p>
  {:else if pending}
    <Skeleton lines={2} />
  {:else}
    <CostTip cost={fallback} unpriced="not known" scope={`${name}, deep dives and the report's AI session`} type="t-tile" />
    <p class="t-secondary line">{ran ? `Added up from ${plural(dives, 'deep dive')} and the report's AI session.` : 'Nothing has run on this asset yet.'}</p>
  {/if}
</div>

<style>
  .cost { display: grid; gap: var(--size-1); padding-top: var(--size-2); }
  .line { margin: 0; color: var(--fg-muted); }
</style>
