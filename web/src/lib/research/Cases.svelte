<!-- Bull, base and bear: what has to be true for each, the move against the benchmark, and the chance. Never coloured. -->
<script lang="ts">
  import type { ReportCall } from './api';
  import { benchWord, cases, signed, tidy } from './words';

  let { call }: { call: ReportCall | null | undefined } = $props();
  const rows = $derived(cases(call));
  const bench = $derived(benchWord(call?.benchmark));
</script>

{#if rows.length}
  <section class="sec" id="cases">
    <header><h2 class="h2">Bull, base and bear</h2><span class="by">Against {bench}{call?.horizon_days ? ` over ${call.horizon_days} days` : ''} · chances add to 100</span></header>
    <ul class="rows bbb">
      {#each rows as c (c.name)}
        <li><b>{c.name}</b><span class="w">{tidy(c.why)}</span><span class="mv">{#if c.move != null}{signed(c.move)}<small>against {bench}</small>{/if}</span><span class="bar"><i style="width:{c.chance ?? 0}%"></i></span><span class="pc">{c.chance != null ? `${c.chance}%` : ''}</span></li>
      {/each}
    </ul>
    {#if call?.invalidation}<p class="note">What would change this view most: {tidy(call.invalidation)}</p>{/if}
  </section>
{/if}

<style>
  .bbb > li { grid-template-columns: 56px minmax(0, 1fr) 90px 110px 44px; align-items: center; }
  .w { font: 400 16.5px/1.45 var(--serif); }
  .mv { font-weight: 600; text-align: right; }
  .mv small { display: block; font-weight: 400; font-size: 12px; color: var(--ink-3); }
  .bar { height: 8px; background: var(--sunk); border-radius: 4px; overflow: hidden; }
  .bar i { display: block; height: 100%; background: var(--ink-2); }
  .pc { text-align: right; font-weight: 600; }
  @media (max-width: 860px) {
    .bbb > li { grid-template-columns: 56px 1fr 44px; }
    .w { grid-column: 1 / -1; grid-row: 2; }
    .bar { display: none; }
  }
</style>
