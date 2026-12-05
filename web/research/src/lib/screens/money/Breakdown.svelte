<!--
  Breakdown: where the spend went, as sorted horizontal bars (console-charts breakdown form), one view at a time
  behind a segmented control: by AI service, by job type, by model. Each row prints the category, a 12 px ink bar
  scaled to the biggest row, the figure (formatUsd, eight digits in the tooltip) and the call count. At most eight
  rows; the rest are named in one line. Bars draw once per mount from the left; a view switch swaps instantly.
  Props: rows ({ key, label, detail?, cost, calls, unpriced }[] per view), view (bindable), period (caption).
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import CostTip from '#lib/components/tips/CostTip.svelte';
  import { motion } from '#lib/motion.svelte';
  import Segmented from '../settings/controls/Segmented.svelte';

  export type View = 'service' | 'job' | 'model';
  export type Row = { key: string; label: string; detail?: string; cost: string; calls: number; unpriced: number };
  let { views, view = $bindable('service'), period }: { views: Record<View, Row[]>; view?: View; period: string } = $props();

  const rows = $derived([...(views[view] ?? [])].sort((a, b) => Number(b.cost) - Number(a.cost) || b.calls - a.calls));
  const shown = $derived(rows.slice(0, 8));
  const rest = $derived(rows.slice(8));
  const max = $derived(Math.max(0, ...shown.map((r) => Number(r.cost))));
  const width = (c: string) => (max > 0 ? Math.max(0, Number(c) / max) : 0);

  let list = $state<HTMLElement | null>(null);
  onMount(() => {
    if (!list || motion.reduced) return;
    const anims = [...list.querySelectorAll<HTMLElement>('[data-fill]')].map((el, i) =>
      el.animate([{ transform: 'scaleX(0)' }, { transform: 'scaleX(1)' }], { duration: 260, delay: 120 + i * 30, easing: 'cubic-bezier(.22, 1, .36, 1)', fill: 'backwards' }));
    const stop = () => anims.forEach((a) => { try { a.finish(); } catch { /* done */ } });
    window.addEventListener('pointerdown', stop, { capture: true, once: true });
    return stop;
  });
</script>

<div class="bd" data-component="Breakdown">
  <div class="bd-bar">
    <Segmented label="Break spend down" bind:value={view} options={[{ value: 'service', label: 'By AI service' }, { value: 'job', label: 'By job' }, { value: 'model', label: 'By model' }]} />
    <span class="t-caption muted">{period}</span>
  </div>
  {#if !shown.length}
    <p class="t-secondary muted empty">No spend to break down for this period.</p>
  {:else}
    <ul class="rows" bind:this={list} data-view={view}>
      {#each shown as r (r.key)}
        <li data-cat={r.key}>
          <span class="name"><span class="who">{r.label}</span>{#if r.detail}<span class="t-caption muted detail">{r.detail}</span>{/if}</span>
          <span class="track" data-fill><i style:transform="scaleX({width(r.cost)})"></i></span>
          <span class="fig"><CostTip cost={{ cost_usd: r.cost, calls: r.calls, unpriced_calls: r.unpriced, scope: period }} /></span>
          <span class="t-data calls muted">{r.calls} {r.calls === 1 ? 'call' : 'calls'}</span>
        </li>
      {/each}
    </ul>
    {#if rest.length}<p class="t-caption muted more">Also {rest.map((r) => r.label).join(', ')}, each smaller.</p>{/if}
  {/if}
</div>

<style>
  .bd { display: grid; gap: var(--size-3); padding-top: var(--size-4); }
  .bd-bar { display: flex; align-items: center; justify-content: space-between; gap: var(--size-3); flex-wrap: wrap; }
  .muted { color: var(--fg-muted); }
  .empty { margin: 0; }
  .rows { margin: 0; padding: 0; list-style: none; }
  li { display: grid; grid-template-columns: minmax(0, 176px) minmax(0, 1fr) 72px 64px; align-items: center; column-gap: var(--size-4); min-height: var(--size-8); padding-block: var(--size-1); border-bottom: 1px solid var(--border-subtle); }
  .name { display: grid; min-width: 0; }
  .who { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .detail { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .track { position: relative; height: 12px; transform-origin: left; }
  .track i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; }
  .fig { justify-self: end; }
  .calls { justify-self: end; }
  .more { margin: 0; }
  @media (width < 1024px) {
    li { grid-template-columns: minmax(0, 1fr) 64px; grid-template-rows: auto auto; row-gap: 6px; padding-block: var(--size-2); }
    .name { grid-column: 1; grid-row: 1; }
    .fig { grid-column: 2; grid-row: 1; }
    .track { grid-column: 1 / -1; grid-row: 2; height: 6px; }
    .calls { display: none; }
  }
</style>
