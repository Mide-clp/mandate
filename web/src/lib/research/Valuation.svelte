<!-- Valuation: where the price stands against fair value, with the range, and the reasoning in rows. -->
<script lang="ts">
  import type { ReportAnswer } from './api';
  import { valueWord } from './words';
  import { dd } from '$lib/desk';

  let { rep }: { rep: ReportAnswer | null } = $props();
  const r = $derived(rep?.report ?? null);
  const v = $derived(rep?.call?.valuation ?? null);
  const gap = $derived(r?.value_gap_pct ?? null);
  const lo = $derived(r?.value_low_pct ?? null);
  const hi = $derived(r?.value_high_pct ?? null);
  const pos = (g: number) => Math.max(1, Math.min(99, 50 + g));
  const side = (g: number) => `${Math.abs(Math.round(g))}% ${g < 0 ? 'below' : 'above'}`;
  const txt = (s: string | undefined) => (s && !/^none\.?$/i.test(s.trim()) ? s : '');
  const rows = $derived(
    ([['What its value rests on', txt(v?.fair_value_basis) || txt(v?.value_measured_in)], ['What the price assumes', txt(v?.market_implied)], ['The gap', txt(v?.gap)], ['What could still go wrong', txt(v?.margin_of_safety)]] as [string, string][]).filter((x) => x[1])
  );
  const like = $derived((v?.comparables ?? []).filter((c): c is string => typeof c === 'string'));
  const has = $derived(gap != null || !!r?.value_word || rows.length > 0);
</script>

{#if r && has}
  <section class="sec" id="valuation">
    <header><h2 class="h2">Valuation</h2><span class="by">From the deep dive of {dd(r.created_at)}</span></header>
    {#if gap != null}
      <p class="vhead">{valueWord(gap, r.value_word)}{Math.abs(gap) >= 5 ? `: about ${side(gap)}` : ''}{#if lo != null && hi != null}<small>between {side(hi)} and {side(lo)}</small>{/if}</p>
      <div class="track" role="img" aria-label="About {side(gap)} fair value">{#if lo != null && hi != null}<span class="band" style="left:{pos(Math.min(lo, hi))}%;width:{Math.abs(pos(hi) - pos(lo))}%"></span>{/if}<span class="mid"></span><span class="dot" style="left:{pos(gap)}%"></span></div>
      <div class="scale"><span>50% below</span><span>Fair value</span><span>50% above</span></div>
    {:else if r.value_word}
      <p class="vhead">{valueWord(null, r.value_word)}</p>
    {/if}
    {#if rows.length || v?.catalysts?.length || like.length}
      <dl class="vrows">
        {#each rows as [l, t] (l)}<div><dt>{l}</dt><dd>{t}</dd></div>{/each}
        {#if v?.catalysts?.length}<div><dt>What would close the gap</dt><dd><ul>{#each v.catalysts as c, i (i)}<li>{c}</li>{/each}</ul></dd></div>{/if}
        {#if like.length}<div><dt>Compared with</dt><dd>{like.join(', ')}</dd></div>{/if}
      </dl>
    {/if}
  </section>
{/if}

<style>
  .vhead { font: 500 24px/1.25 var(--serif); padding-top: 16px; }
  .vhead small { font: 400 14px var(--sans); color: var(--ink-2); margin-left: 8px; }
  .track { position: relative; height: 8px; margin: 14px 0 4px; background: var(--sunk); border-radius: 4px; }
  .band { position: absolute; top: 0; bottom: 0; background: var(--rule-2); }
  .mid { position: absolute; left: 50%; top: -4px; bottom: -4px; width: 1px; background: var(--ink-3); }
  .dot { position: absolute; top: 50%; width: 12px; height: 12px; margin: -6px 0 0 -6px; border-radius: 50%; background: var(--ink); box-shadow: 0 0 0 2px var(--paper); }
  .scale { display: flex; justify-content: space-between; font-size: 11.5px; color: var(--ink-3); }
  .vrows { margin: 12px 0 0; }
  .vrows > div { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: 16px; padding: 12px 0; border-bottom: 1px solid var(--rule); }
  .vrows dt { color: var(--ink-2); font-size: 14px; }
  .vrows dd { margin: 0; overflow-wrap: anywhere; }
  .vrows ul { margin: 0; padding-left: 18px; }
  @media (max-width: 860px) { .vrows > div { grid-template-columns: 1fr; gap: 2px; } }
</style>
