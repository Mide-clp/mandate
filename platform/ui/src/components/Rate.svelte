<!--
  Rate: prints one rate in the one correct way.
  It shows the figure, the count behind it and its 90% range.
  Below the minimum, it shows "Too few to judge", with the count so far and the size it needs.
  It has three states, the same as go/rate Share.State():
    none: nothing is counted yet (`none` gives the words);
    counts; rate.
  Props: share (a go/rate Share as served) or k, n and min (default 30); noun and one (plural and singular, for
  example "tokens", "token"); what (what k counts, for example "still trading a week later"); none (words for
  nothing yet); inline (one line in a sentence or table cell, with no bar); label (a micro-label above the figure).
  The range bar is readable without colour: a band from low to high and a tick at the figure.
  The words next to it give the same numbers, so the bar is hidden from screen readers.
-->
<script lang="ts">
  import { share as shareOf, stateOf, pct, count, type Share } from './rate';
  let {
    share: given, k = 0, n = 0, min = 30, noun = 'cases', one, what = '', none = 'None yet.', inline = false, label,
  }: { share?: Share; k?: number; n?: number; min?: number; noun?: string; one?: string; what?: string; none?: string; inline?: boolean; label?: string } = $props();
  const s = $derived(given ?? shareOf(k, n, min));
  const st = $derived(stateOf(s));
  const need = $derived(s.min ?? min);
  const unit = (x: number) => (x === 1 ? (one ?? noun) : noun);
  const of = $derived(`${count(s.k)} of ${count(s.n)} ${unit(s.n)}${what ? ` ${what}` : ''}`);
  const range = $derived(s.lo != null && s.hi != null ? `${pct(s.lo)} to ${pct(s.hi)}` : '');
  const fewWords = $derived(`${of} so far. A rate is printed from ${count(need)}.`);
</script>

{#if inline}
  <span class="rate-inline" data-component="Rate" data-state={st}>
    {#if st === 'rate'}<span class="fig">{pct(s.value ?? 0)}</span> <span class="muted">({of}; 90% range {range})</span>
    {:else if st === 'counts'}<span class="few">Too few to judge</span> <span class="muted">({count(s.k)} of {count(s.n)}; needs {count(need)})</span>
    {:else}<span class="muted">{none}</span>{/if}
  </span>
{:else}
  <div class="rate" data-component="Rate" data-state={st}>
    {#if label}<span class="t-label lab">{label}</span>{/if}
    {#if st === 'rate'}
      <span class="big">{pct(s.value ?? 0)}</span>
      <span class="t-secondary line">{of}</span>
      <span class="bar" aria-hidden="true">
        <span class="band" style:left="{(s.lo ?? 0) * 100}%" style:width="{((s.hi ?? 0) - (s.lo ?? 0)) * 100}%"></span>
        <span class="tick" style:left="{(s.value ?? 0) * 100}%"></span>
      </span>
      <span class="t-secondary line muted">90% range {range}</span>
    {:else if st === 'counts'}
      <span class="big few">Too few to judge</span>
      <span class="t-secondary line muted">{fewWords}</span>
    {:else}
      <span class="t-secondary line muted">{none}</span>
    {/if}
  </div>
{/if}

<style>
  .rate { display: grid; gap: var(--size-1); min-width: 0; max-width: 100%; }
  .lab { color: var(--fg-muted); }
  .big { font-family: var(--font-figure); font-size: var(--text-h1); line-height: var(--text-h1-lh); color: var(--fg); font-variant-numeric: tabular-nums; }
  .big.few { font-family: inherit; font-size: var(--text-body); line-height: var(--text-body-lh); font-weight: 600; }
  .line { color: var(--fg); }
  .muted { color: var(--fg-muted); }
  .bar { position: relative; display: block; height: 8px; max-width: 240px; margin-block: var(--size-1); border-bottom: 1px solid var(--border); }
  .band { position: absolute; bottom: 0; height: 6px; background: var(--bg-element); border: 1px solid var(--border-hover); border-bottom: 0; box-sizing: border-box; }
  .tick { position: absolute; bottom: -1px; width: 2px; height: 9px; margin-left: -1px; background: var(--fg); }
  .rate-inline .fig { font-family: var(--font-figure); font-variant-numeric: tabular-nums; color: var(--fg); }
  .rate-inline .few { color: var(--fg); font-weight: 600; }
</style>
