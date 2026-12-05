<!--
  BudgetTube: the daily budget as a tube that fills with today's spend, with the two points where the worker holds
  work back marked on it: deep jobs stop when half the day is spent, standard jobs when four fifths are, and at the
  end everything waits for 00:00 UTC. The fill pours in the first time the card scrolls into view, and when the
  amount being previewed changes it slides to its new length (transform only). A small tick shows the share even when
  it is a sliver. The key under the tube says it in words, never colour alone.
  Props: used (0 to 1, today's spend over the budget), deep and standard (the shares that must be left).
-->
<script lang="ts">
  let { used, deep = 0.5, standard = 0.2 }: { used: number; deep?: number; standard?: number } = $props();
  const u = $derived(Math.max(0, Math.min(1, used)));
  const marks = $derived([
    { at: 1 - deep, label: 'Deep jobs stop' },
    { at: 1 - standard, label: 'Standard stop' },
  ]);
</script>

<div class="tube" data-component="BudgetTube">
  <div class="glass">
    <i class="fill" style:transform="scaleX({Math.max(u, 0.004)})"></i>
    {#each marks as m (m.label)}<b class="mark" style:left={`${m.at * 100}%`}></b>{/each}
    <span class="cap" aria-hidden="true"></span>
  </div>
  <ul class="labels t-data">
    {#each marks as m (m.label)}<li><b class="tick"></b>{m.label}</li>{/each}
    <li><b class="tick end"></b>All wait</li>
  </ul>
</div>

<style>
  .tube { display: grid; gap: var(--size-2); }
  .glass { position: relative; height: 22px; border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1.5px var(--fg); overflow: hidden; }
  .fill { position: absolute; inset: 3px; border-radius: var(--radius-pill); background: var(--fg); transform-origin: left; }
  .mark { position: absolute; top: 0; bottom: 0; width: 1.5px; background: var(--fg-muted); }
  .cap { position: absolute; right: 0; top: 0; bottom: 0; width: 6px; background: var(--fg-danger); }
  .labels { display: flex; flex-wrap: wrap; gap: 2px var(--size-4); margin: 0; padding: 0; list-style: none; font-size: var(--text-micro); color: var(--fg-muted); }
  .labels li { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  .tick { width: 1.5px; height: 10px; background: var(--fg-muted); }
  .tick.end { width: 6px; background: var(--fg-danger); }
  @media (prefers-reduced-motion: no-preference) {
    .fill { transition: transform 280ms var(--ease-studio); }
    :global([data-reveal="wait"]) .fill { opacity: 0; }
    :global([data-reveal="in"]) .fill { animation: settings-pour 900ms 250ms var(--ease-studio) both; }
    :global(.pop:hover) .mark { animation: settings-mark-nudge 600ms var(--ease-spring) both; }
  }
  @keyframes -global-settings-pour { from { opacity: 0; scale: 0 1; } }
  @keyframes -global-settings-mark-nudge { 40% { scale: 1 1.6; } }
</style>
