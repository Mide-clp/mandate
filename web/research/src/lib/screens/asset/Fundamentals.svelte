<!--
  Fundamentals: a stock's figures from the nightly data snapshot (the asset page redesign, section 6 for a stock).
  A grid of stat tiles (market cap, price to sales, forward and trailing P/E, gross margin, revenue growth, short
  interest, days to cover, days to earnings, the 52 week range, beta), then the analysts' consensus target as a
  range bar with the price on it when the snapshot has one. A figure the snapshot did not carry says "not in the
  snapshot" with the reason in its title; nothing is guessed or fetched here.
  Props: data (Fundamentals | null), price (number | null), pending.
  Hooks: [data-component="Fundamentals"], [data-fund={key}], [data-consensus].
-->
<script lang="ts">
  import Skeleton from '#lib/components/Skeleton.svelte';
  import type { Fundamentals } from './api';
  import { money, unitText, dayText } from './words';

  let { data, price = null, pending = false }: { data: Fundamentals | null; price?: number | null; pending?: boolean } = $props();
  const fmt = (v: number | null, unit: string) => (v === null ? null : unit === 'usd' ? money(v) : unit === 'days' ? `${Math.round(v)} days` : unitText(v, unit === 'multiple' ? 'x' : unit));
  const have = $derived((data?.figures ?? []).filter((f) => f.value !== null));
  const missing = $derived((data?.figures ?? []).filter((f) => f.value === null));
  const c = $derived(data?.consensus ?? null);
  const range = $derived.by(() => {
    if (!c || c.low === null || c.high === null || c.high <= c.low) return null;
    const lo = Math.min(c.low, price ?? c.low), hi = Math.max(c.high, price ?? c.high);
    const x = (v: number) => ((v - lo) / (hi - lo || 1)) * 100;
    return { low: x(c.low), high: x(c.high), mean: c.mean === null ? null : x(c.mean), price: price === null ? null : x(price) };
  });
</script>

<div class="fd" data-component="Fundamentals">
  {#if pending && !data}<Skeleton lines={3} />
  {:else if !data || !data.figures.length}
    <p class="t-secondary muted">No data snapshot for this stock yet; the nightly snapshot adds one.</p>
  {:else}
    <dl class="tiles">
      {#each have as f (f.key)}
        <div class="tile" data-fund={f.key}><dt class="t-caption">{f.label}</dt><dd class="t-data">{fmt(f.value, f.unit)}</dd></div>
      {/each}
    </dl>
    {#if c}
      <div class="cons" data-consensus>
        <p class="t-label k">Analysts' target{#if c.analysts !== null}<span class="t-caption n"> · {Math.round(c.analysts)} analysts</span>{/if}{#if c.rating}<span class="t-caption n"> · consensus {c.rating.replace(/_/g, ' ')}</span>{/if}</p>
        {#if range}
          <div class="rbar" role="img" aria-label={`Target low ${money(c.low)}, mean ${money(c.mean)}, high ${money(c.high)}${price !== null ? `; price ${money(price)}` : ''}.`}>
            <span class="span" style:left={`${range.low}%`} style:right={`${100 - range.high}%`}></span>
            {#if range.mean !== null}<span class="mean" style:left={`${range.mean}%`}></span>{/if}
            {#if range.price !== null}<span class="px" style:left={`${range.price}%`}></span>{/if}
          </div>
          <p class="t-caption legend"><span>Low {money(c.low)}</span><span>Mean {money(c.mean)}</span><span>High {money(c.high)}</span>{#if price !== null}<span class="pxk">Price {money(price)}</span>{/if}</p>
        {:else if c.mean !== null}<p class="t-data">Mean target {money(c.mean)}</p>{/if}
      </div>
    {/if}
    {#if missing.length}
      <p class="t-caption muted" title={missing.map((m) => `${m.label}: ${m.reason ?? 'not carried'}`).join('\n')}>Not in the snapshot: {missing.map((m) => m.label.toLowerCase()).join(', ')}.</p>
    {/if}
    {#if data.as_of}<p class="t-caption muted">Data snapshot of {dayText(data.as_of)}.</p>{/if}
  {/if}
</div>

<style>
  .fd { display: grid; gap: var(--size-4); min-width: 0; }
  .muted { margin: 0; color: var(--fg-muted); }
  .tiles { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0; margin: 0; border-top: 1px solid var(--border-subtle); }
  @media (width >= 640px) { .tiles { grid-template-columns: repeat(4, minmax(0, 1fr)); } }
  .tile { display: grid; gap: 2px; padding: var(--size-3) var(--size-3) var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); min-width: 0; }
  dt { color: var(--fg-muted); }
  dd { margin: 0; }
  .cons { display: grid; gap: var(--size-2); }
  .k { margin: 0; }
  .n { color: var(--fg-muted); text-transform: none; letter-spacing: 0; }
  .rbar { position: relative; height: 18px; }
  .rbar::before { content: ""; position: absolute; left: 0; right: 0; top: 50%; height: 1px; background: var(--border-subtle); }
  .span { position: absolute; top: 5px; bottom: 5px; background: var(--bg-element-active); border-radius: 4px; }
  .mean { position: absolute; top: 2px; bottom: 2px; width: 2px; margin-left: -1px; background: var(--fg); }
  .px { position: absolute; top: 50%; width: 10px; height: 10px; margin: -5px 0 0 -5px; border-radius: var(--radius-pill); background: var(--fg-accent, var(--fg)); box-shadow: 0 0 0 2px var(--bg-app); }
  .legend { display: flex; flex-wrap: wrap; justify-content: space-between; gap: var(--size-2); margin: 0; color: var(--fg-muted); }
  .pxk { color: var(--fg); }
</style>
