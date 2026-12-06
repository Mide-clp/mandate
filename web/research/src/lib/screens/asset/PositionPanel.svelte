<!--
  PositionPanel: what you hold and how it is doing. For a
  held asset: quantity, average cost, value, P&L in dollars and percent, weight in its book and days held, then each
  book's line when more than one holds it, and the exit plan; under them the chart with a segmented switch, Value held
  (the default: ValueHeldChart) or Price (the page's price chart with your entry and the thesis floor drawn on it). The
  switch crossfades the two, as the book's Total and By asset switch does; reduced motion shortens it to a quick fade.
  An asset not held shows the price chart alone, under a line saying nothing is held.
  Props: position (AssetPosition | null), pending, price (snippet: the price chart), hot (bindable marker key).
  Hooks: [data-component="PositionPanel"], [data-pos={key}], [data-book-row], [data-view={value|price}].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { fade } from 'svelte/transition';
  import { cubicInOut } from 'svelte/easing';
  import { motion } from '#lib/motion.svelte';
  import Segmented from '#lib/screens/settings/controls/Segmented.svelte';
  import Skeleton from '#lib/components/Skeleton.svelte';
  import { who } from '#lib/mandate/me.svelte';
  import ValueHeldChart from './ValueHeldChart.svelte';
  import type { AssetPosition } from './api';
  import { money, signedMoney, signedPct, qtyText, dayText, dir } from './words';

  let { position, pending = false, price, holding = null, hot = $bindable(null) }: { position: AssetPosition | null; pending?: boolean; price: Snippet; /** What the wallet in view holds of this coin, as one sentence. */ holding?: string | null; hot?: string | null } = $props();

  type View = 'value' | 'price';
  let view = $state<View>('value');
  const held = $derived(!!position?.held);
  const show = $derived<View>(held && (position?.history.length ?? 0) > 0 ? view : 'price');
  const VIEWS: { value: View; label: string }[] = [{ value: 'value', label: 'Value held' }, { value: 'price', label: 'Price' }];
  const books = $derived(Object.fromEntries([...(position?.books ?? []).map((b) => [b.portfolio_id, b.book]), ...(position?.trades ?? []).map((t) => [t.portfolio_id, t.book])]));
  function cross(node: Element) { return fade(node, { duration: motion.reduced ? 120 : 280, easing: cubicInOut }); }
  const weight = $derived(position?.books.length === 1 && position.books[0].weight !== null ? position.books[0].weight * 100 : null);
  const ladder = $derived.by(() => {
    const raw = position?.exit_plan;
    if (!Array.isArray(raw) || !raw.length) return null;
    return (raw as { label?: string; price?: number; sell?: string }[]).map((r) => `${Number.isFinite(Number(r.price)) ? money(Number(r.price)) : 'a level'}${r.sell ? ` (sell ${r.sell})` : ''}`).join(' · ');
  });
</script>

<div class="pp" data-component="PositionPanel">
  {#if pending && !position}
    <Skeleton lines={2} />
  {:else if held && position}
    <dl class="figs">
      <div data-pos="qty"><dt class="t-caption">Quantity</dt><dd class="t-data">{qtyText(position.qty)}</dd></div>
      <div data-pos="avg"><dt class="t-caption">Average cost</dt><dd class="t-data">{money(position.avg_cost)}</dd></div>
      <div data-pos="value"><dt class="t-caption">Value</dt><dd class="t-data">{money(position.value)}</dd></div>
      <div data-pos="pnl"><dt class="t-caption">P&amp;L</dt><dd class="t-data pnl" data-dir={dir(position.pnl)}>{signedMoney(position.pnl)} ({signedPct(position.pnl_pct)})</dd></div>
      {#if weight !== null}<div data-pos="weight"><dt class="t-caption">Weight</dt><dd class="t-data">{weight.toFixed(1)}%</dd></div>{/if}
      {#if position.days_held !== null}<div data-pos="days"><dt class="t-caption">Held</dt><dd class="t-data">{position.days_held === 1 ? '1 day' : `${position.days_held} days`}</dd></div>{/if}
    </dl>
    {#if position.books.length > 1}
      <ul class="books">
        {#each position.books as b (b.portfolio_id)}
          <li data-book-row class="t-caption"><span class="bk">{b.book}</span><span class="t-data">{qtyText(b.qty)} at {money(b.avg_cost)}</span><span class="t-data">{money(b.value)}</span><span class="t-data pnl" data-dir={dir(b.pnl)}>{signedPct(b.pnl_pct)}</span></li>
        {/each}
      </ul>
    {:else if position.books[0]}
      <p class="t-caption muted">In {position.books[0].book}{position.opened_at ? `, opened ${dayText(position.opened_at)}` : ''}. Paper position: no real money moves.</p>
    {/if}
    <p class="t-caption muted">{ladder ? `Exit plan: ${ladder}.` : 'Exit plan: none set.'}</p>
  {:else}
    <p class="t-secondary" class:muted={!holding} data-pos="none">{holding ?? (who.admin ? 'No wallet in view.' : 'Enter a wallet above to see what it holds.')}{position?.realized ? ` Banked from earlier trades: ${signedMoney(position.realized)}.` : ''}</p>
  {/if}

  <div class="stage">
    {#if held && position?.history.length}
      <Segmented options={VIEWS} bind:value={view} label="What the chart shows" />
    {/if}
    <div class="views">
      {#key show}
        <div class="view" data-view={show} in:cross out:cross>
          {#if show === 'value' && position}
            <ValueHeldChart days={position.history} trades={position.trades} {books} bind:hot />
          {:else}
            {@render price()}
          {/if}
        </div>
      {/key}
    </div>
  </div>
</div>

<style>
  .pp { display: grid; gap: var(--size-4); min-width: 0; }
  .figs { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-3) var(--size-5); margin: 0; }
  @media (width >= 640px) { .figs { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
  @media (width >= 1024px) { .figs { display: flex; flex-wrap: wrap; } }
  .figs div { display: grid; gap: 2px; min-width: 0; }
  dt { color: var(--fg-muted); }
  dd { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); }
  .pnl[data-dir="up"] { color: var(--fg-success); }
  .pnl[data-dir="down"] { color: var(--fg-danger); }
  .books { display: grid; margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .books li { display: grid; grid-template-columns: minmax(0, 1.5fr) repeat(3, auto); gap: var(--size-3); padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .bk { color: var(--fg); }
  .muted { margin: 0; color: var(--fg-muted); }
  .stage { display: grid; gap: var(--size-3); min-width: 0; }
  .views { display: grid; min-width: 0; }
  .view { grid-area: 1 / 1; min-width: 0; }
</style>
