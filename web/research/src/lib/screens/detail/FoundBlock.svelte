<!--
  FoundBlock: why the mandate found the asset (GET /api/subjects/{id}/finding). One plain lead sentence (when, which
  feed, how often it was seen), the find's own reason and the Scout's thesis line when the feeds branch has stored them
  (null-safe: absent fields are simply not rows), the figures the listing carried on the day, a link to the listing it
  saw, and where the find stands now. An asset no feed found says so.
  Props: finding (null while loading), pending.
  Hooks: [data-component="FoundBlock"], [data-found-reason], [data-found-thesis], [data-found-at].
-->
<script lang="ts">
  import Skeleton from '#lib/components/Skeleton.svelte';
  import type { SubjectFinding } from './api';
  import { dayOnly } from './copy';
  import { usd, priceText } from './market';
  let { finding, pending = false }: { finding: SubjectFinding | null; pending?: boolean } = $props();
  const c = $derived(finding?.candidate ?? null);
  const at = $derived.by(() => {
    const s = c?.signals ?? {};
    const parts: string[] = [];
    if (s.price_usd) parts.push(`price ${priceText(s.price_usd)}`);
    if (s.market_cap_usd) parts.push(`market cap ${usd(s.market_cap_usd)}`);
    if (s.market_cap_rank) parts.push(`rank ${Math.round(s.market_cap_rank)}`);
    if (s.volume_24h_usd) parts.push(`volume ${usd(s.volume_24h_usd)} a day`);
    if (s.tvl_usd) parts.push(`${usd(s.tvl_usd)} locked`);
    if (s.tvl_change_7d_pct !== undefined) parts.push(`${s.tvl_change_7d_pct > 0 ? '+' : ''}${Math.round(s.tvl_change_7d_pct * 10) / 10}% in 7 days`);
    if (s.liquidity_usd) parts.push(`${usd(s.liquidity_usd)} in pools`);
    if (s.boost_amount) parts.push(`boosted ${Math.round(s.boost_amount)} on DexScreener`);
    return parts;
  });
  const safe = (u: string | undefined) => (u && /^https?:\/\//.test(u) ? u : null);
</script>

<div class="found" data-component="FoundBlock">
  {#if pending && !finding}
    <Skeleton lines={3} />
  {:else if c}
    <p class="t-body lead">Found {dayOnly(c.first_seen)}. {c.why}.</p>
    {#if c.reason}
      <div class="quote" data-found-reason><p class="t-label k">The feed's reason</p><p class="t-body">{c.reason}</p></div>
    {/if}
    {#if finding?.scout?.thesis}
      <div class="quote" data-found-thesis><p class="t-label k">Screening note</p><p class="t-body">{finding.scout.thesis}</p></div>
    {/if}
    <dl class="rows">
      {#if at.length}<div><dt class="t-caption">On the listing</dt><dd class="t-secondary" data-found-at>{at.join(', ')}</dd></div>{/if}
      <div><dt class="t-caption">Now</dt><dd class="t-secondary">{c.next}{c.drop_reason ? `: ${c.drop_reason}` : ''}</dd></div>
      {#if safe(c.url)}<div><dt class="t-caption">Source</dt><dd class="t-secondary"><a class="link" href={safe(c.url)} target="_blank" rel="noopener noreferrer">The listing it saw<span class="sr-only"> (opens in new tab)</span></a></dd></div>{/if}
    </dl>
  {:else if finding}
    <p class="t-secondary muted">No feed found it: it was added by hand, from a list or from the paper book, so there is no listing, safety check or initial screen for it.</p>
  {/if}
</div>

<style>
  .found { display: grid; gap: var(--size-3); }
  .lead { margin: 0; }
  .quote { display: grid; gap: var(--size-1); padding-left: var(--size-3); border-left: 2px solid var(--border-strong); }
  .quote p { margin: 0; }
  .k { color: var(--fg-muted); }
  .rows { display: grid; gap: var(--size-1); margin: 0; }
  .rows div { display: grid; grid-template-columns: 112px minmax(0, 1fr); gap: var(--size-3); align-items: baseline; }
  dt { color: var(--fg-muted); }
  dd { margin: 0; }
  .muted { color: var(--fg-muted); margin: 0; }
</style>
