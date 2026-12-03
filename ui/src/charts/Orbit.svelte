<!--
  Orbit: the harness and its AI services as a small orrery. The ink core carries how many AI sessions are running;
  each service is a satellite on the ring, filled green when usable and a hollow red ring when paused. The ring turns
  slowly only while a session runs (motion means work is happening) and the core sends out a soft ring each beat;
  standing still means nothing is running. Names are spelled out beside it, so the colour is never the only signal.
  Shared by platform/ui (decision D23): the words are props (okWord, offWord, coreLabel) so a console names its own
  satellites (Meme Desk: the entry analyst, position manager and stop rules around the head trader's reviews today);
  the ring also turns while `live` is set, and a hollow core says the centre is not answering.
  Props: services ({ name, ok, word? }[]), running (the core's count), live (spin even when running is 0), hollow,
  okWord, offWord, coreLabel (accessible name of the core's count).
-->
<script lang="ts">
  let { services, running, live = false, hollow = false, okWord = 'usable', offWord = 'paused', coreLabel = 'sessions running' }: {
    services: { name: string; ok: boolean; word?: string }[]; running: number; live?: boolean; hollow?: boolean; okWord?: string; offWord?: string; coreLabel?: string;
  } = $props();
  const spinning = $derived(running > 0 || live);
  const sats = $derived(services.map((s, i) => {
    const a = (i / Math.max(1, services.length)) * 2 * Math.PI - Math.PI / 2;
    return { ...s, x: 50 + 38 * Math.cos(a), y: 50 + 38 * Math.sin(a) };
  }));
</script>

<div class="orbit" class:spinning class:hollow data-component="Orbit">
  <svg viewBox="0 0 100 100" role="img" aria-label={`${running} ${coreLabel}; ${services.filter((s) => s.ok).length} of ${services.length} ${okWord}`} focusable="false">
    <circle class="ring" cx="50" cy="50" r="38" />
    <circle class="ring faint" cx="50" cy="50" r="26" />
    {#if spinning}<circle class="beat" cx="50" cy="50" r="14" />{/if}
    <g class="sats">
      {#each sats as s (s.name)}
        <circle class="sat" class:ok={s.ok} class:off={!s.ok} cx={s.x} cy={s.y} r="5" />
      {/each}
    </g>
    <circle class="core" cx="50" cy="50" r="14" />
    <text class="n" x="50" y="50">{running}</text>
  </svg>
  <ul class="names t-secondary">
    {#each services as s (s.name)}<li class:ok={s.ok} class:off={!s.ok}>{s.name}<span>{s.word ?? (s.ok ? okWord : offWord)}</span></li>{/each}
  </ul>
</div>

<style>
  .orbit { display: grid; grid-template-columns: 112px minmax(0, 1fr); align-items: center; gap: var(--size-4); }
  svg { width: 112px; height: 112px; overflow: visible; }
  .ring { fill: none; stroke: var(--border); stroke-width: 0.6; stroke-dasharray: 1.5 2.5; }
  .faint { stroke: var(--border-subtle); }
  .core { fill: var(--fg); }
  .hollow .core { fill: var(--bg-app); stroke: var(--fg-danger); stroke-width: 1.5; }
  .hollow .n { fill: var(--fg-danger); }
  .n { fill: var(--bg-app); font-family: var(--font-figure); font-variant-numeric: var(--figure-numeric); font-size: var(--text-micro); text-anchor: middle; dominant-baseline: central; }
  .beat { fill: none; stroke: var(--fg); stroke-width: 0.8; transform-box: fill-box; transform-origin: center; opacity: 0; }
  .sat { stroke-width: 1.5; }
  .sat.ok { fill: var(--fg-success); stroke: var(--bg-app); }
  .sat.off { fill: var(--bg-app); stroke: var(--fg-danger); }
  .sats { transform-origin: 50px 50px; }
  .names { margin: 0; padding: 0; list-style: none; display: grid; gap: 4px; }
  .names li { display: flex; justify-content: space-between; gap: var(--size-2); }
  .names li::before { content: ""; align-self: center; width: 6px; height: 6px; margin-right: 2px; border-radius: var(--radius-pill); flex: none; }
  .names li.ok::before { background: var(--fg-success); }
  .names li.off::before { box-shadow: inset 0 0 0 1.5px var(--fg-danger); }
  .names li { justify-content: start; align-items: baseline; }
  .names span { margin-left: auto; color: var(--fg-muted); }
  .names li.off span { color: var(--fg-danger); }
  @media (prefers-reduced-motion: no-preference) {
    .spinning .sats { animation: orbit-spin 36000ms linear infinite; }
    .spinning .beat { animation: orbit-beat 2400ms var(--ease-enter) infinite; }
    :global(.pop:hover) .spinning .sats { animation-duration: 12000ms; }
    /* Standing still, the ring only answers the pointer with a short quarter-nudge, so it never looks like work. */
    .orbit:not(.spinning) .sats { transition: rotate 300ms var(--ease-studio); }
    :global(.pop:hover) .orbit:not(.spinning) .sats { rotate: 18deg; }
  }
  @keyframes -global-orbit-spin { to { rotate: 360deg; } }
  @keyframes -global-orbit-beat { from { opacity: 0.6; scale: 1; } to { opacity: 0; scale: 2.4; } }
</style>
