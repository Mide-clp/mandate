<!--
  StopLanes: what stopping does to running jobs, drawn as three lanes of work crossing a dashed stop line. Cancel
  mode: each bar runs up to the line and is cut there (a short mark where it was cut). Let them finish: the bars run
  through the line to the end, and only the waiting dots behind it hold. The bars run on a loop while the card is in
  view so the difference is seen, not read; under reduced motion they stand at their end state. The card's line
  says the same in words.
  Props: mode ('abort' | 'finish').
Shared by platform/ui (decision D23): the lanes and words are props, so Meme Desk draws its circuit breakers and stop rules as lanes cut at their lines:
  each lane has a label, where its line sits (stop, 0 to 1), today's reading (0 to 1) and whether it was crossed.
  Without lanes it draws the research console's three stop lanes by mode.
  Props also: lanes ({ label, stop, reading, crossed?, word? }[]), words ({ wait, stop, end }).
-->
<script lang="ts">
  import { reveal } from '../motion/reveal';
  let { mode = 'abort', lanes, words }: {
    mode?: 'abort' | 'finish'; lanes?: { label: string; stop: number; reading: number; crossed?: boolean; word?: string }[]; words?: { wait: string; stop: string; end: string };
  } = $props();
  const w = $derived(words ?? { wait: 'waiting', stop: 'stop', end: mode === 'abort' ? 'cancelled' : 'finished' });
</script>

{#if lanes}
<ul class="breakers" data-component="StopLanes" {@attach reveal(0)}>
  {#each lanes as l, i (l.label)}
    <li style:--i={i} style:--stop={`${Math.min(1, Math.max(0, l.stop)) * 100}%`} style:--read={Math.min(1, Math.max(0, l.reading))} data-crossed={l.crossed || l.reading >= l.stop ? '' : undefined}>
      <span class="bl t-caption">{l.label}</span>
      <span class="btrack" aria-hidden="true"><i class="brun"></i><b class="bline"></b></span>
      <span class="bw t-data">{l.word ?? `${Math.round(l.reading * 100)}% of the line`}</span>
    </li>
  {/each}
</ul>
{:else}
<div class="lanes" data-mode={mode} data-component="StopLanes" {@attach reveal(0)}>
  {#each [0, 1, 2] as i (i)}
    <div class="lane" style:--i={i}>
      <span class="wait" aria-hidden="true"><b></b><b></b></span>
      <span class="track"><i class="run"></i>{#if mode === 'abort'}<i class="cut"></i>{/if}</span>
    </div>
  {/each}
  <span class="stop" aria-hidden="true"></span>
  <div class="ends t-data"><span>{w.wait}</span><span>{w.stop}</span><span>{w.end}</span></div>
</div>
{/if}

<style>
  .lanes { position: relative; display: grid; gap: 8px; --stop: 58%; }
  .lane { display: grid; grid-template-columns: 26px minmax(0, 1fr); align-items: center; gap: var(--size-2); }
  .wait { display: flex; gap: 4px; }
  .wait b { width: 8px; height: 8px; border-radius: var(--radius-pill); box-shadow: inset 0 0 0 1.5px var(--fg-muted); }
  .track { position: relative; height: 10px; border-bottom: 1px solid var(--border-subtle); }
  .run { position: absolute; left: 0; top: 0; bottom: 0; width: 100%; background: var(--fg); transform-origin: left; border-radius: var(--radius-pill); }
  .lanes[data-mode="abort"] .run { width: var(--stop); }
  .cut { position: absolute; top: -3px; bottom: -3px; left: var(--stop); width: 2px; background: var(--fg-danger); }
  .stop { position: absolute; top: -4px; bottom: 22px; left: calc(34px + (100% - 34px) * 0.58); border-left: 1.5px dashed var(--fg-danger); }
  .ends { display: flex; justify-content: space-between; padding-left: 34px; color: var(--fg-muted); font-size: var(--text-micro); }
  .ends span:first-child { margin-left: -34px; }
  .breakers { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-3); }
  .breakers li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 4px var(--size-3); align-items: center; }
  .bl { grid-column: 1 / -1; color: var(--fg-muted); }
  .btrack { position: relative; height: 10px; border-bottom: 1px solid var(--border-subtle); }
  .brun { position: absolute; left: 0; top: 0; bottom: 0; width: min(calc(var(--read) * 100%), 100%); background: var(--fg); border-radius: var(--radius-pill); transform-origin: left; }
  .bline { position: absolute; top: -5px; bottom: -5px; left: var(--stop); border-left: 1.5px dashed var(--fg-danger); }
  [data-crossed] .brun { background: var(--fg-danger); }
  [data-crossed] .bw { color: var(--fg-danger); }
  .bw { color: var(--fg-muted); font-size: var(--text-micro); }
  @media (prefers-reduced-motion: no-preference) {
    :global([data-reveal="in"]) .brun { animation: settings-pour 900ms calc(200ms + var(--i) * 120ms) var(--ease-studio) both; }
    :global([data-reveal="in"]) .run { animation: settings-lane-run 2400ms calc(var(--i) * 260ms) var(--ease-studio) infinite; }
    :global([data-reveal="in"]) .cut { animation: settings-cut 2400ms calc(var(--i) * 260ms) var(--ease-studio) infinite; }
  }
  @keyframes -global-settings-pour { from { opacity: 0; scale: 0 1; } }
  @keyframes -global-settings-lane-run { 0% { scale: 0 1; } 55%, 90% { scale: 1 1; opacity: 1; } 100% { scale: 1 1; opacity: 0; } }
  @keyframes -global-settings-cut { 0%, 50% { opacity: 0; scale: 1 0; } 60%, 90% { opacity: 1; scale: 1 1; } 100% { opacity: 0; } }
</style>
