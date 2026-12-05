<!--
  Pipeline: where every asset stands, as a line of stations read left to right (Research desk card "Where every asset
  stands"). Each station is a stage (new finds, screened, research done, watching, holding); its disc grows with the
  square root of how many assets sit there, so the area reads as the count, and the count is printed under it. While
  new finds wait, small dots travel along the line from the first station: work is waiting to move through. Nothing
  waiting, the line stands still. The discs pop in one after another the first time the card rises into view.
  Props: stages ({ key, label, n }[]), flowing (true when something waits for a quick screen).
-->
<script lang="ts">
  let { stages, flowing = false }: { stages: { key: string; label: string; n: number }[]; flowing?: boolean } = $props();
  const max = $derived(Math.max(1, ...stages.map((s) => s.n)));
  const size = (n: number) => (n > 0 ? 10 + 30 * Math.sqrt(n / max) : 6);
</script>

<div class="pipe" class:flowing data-component="Pipeline" style:--n={stages.length}>
  <div class="track" aria-hidden="true">
    <span class="rail"></span>
    {#if flowing}{#each [0, 1, 2] as k (k)}<span class="run" style:--k={k}><i></i></span>{/each}{/if}
  </div>
  <ol class="stations">
    {#each stages as s, i (s.key)}
      <li style:--d={`${i * 90}ms`}>
        <span class="slot"><b class="disc" class:none={s.n === 0} style:--s={`${size(s.n)}px`}></b></span>
        <span class="n t-data">{s.n}</span>
        <span class="lb t-caption">{s.label}</span>
      </li>
    {/each}
  </ol>
</div>

<style>
  .pipe { position: relative; }
  .track { position: absolute; left: calc(50% / var(--n)); right: calc(50% / var(--n)); top: 18px; height: 6px; overflow: hidden; }
  .rail { position: absolute; inset: 2px 0; background: var(--border); }
  .run { position: absolute; inset: 0; }
  .run i { position: absolute; left: 0; top: 0; width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--fg); opacity: 0; }
  .stations { position: relative; display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); margin: 0; padding: 0; list-style: none; }
  li { display: grid; justify-items: center; gap: 2px; min-width: 0; text-align: center; }
  .slot { display: grid; place-items: center; height: 42px; }
  .disc { width: var(--s); height: var(--s); border-radius: var(--radius-pill); background: var(--fg); box-shadow: 0 0 0 3px var(--bg-app); }
  .disc.none { background: var(--bg-app); box-shadow: 0 0 0 3px var(--bg-app), inset 0 0 0 1.5px var(--fg-muted); }
  .n { font-weight: 500; }
  .lb { color: var(--fg-muted); max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .disc { transition: scale 200ms var(--ease-studio); }
  @media (hover: hover) { :global(.pop:hover) li:first-child .disc { scale: 1.12; } }
  @media (prefers-reduced-motion: no-preference) {
    .flowing .run { animation: rs-flow 4800ms calc(var(--k) * -1600ms) linear infinite; }
    .flowing .run i { opacity: 1; }
    :global([data-reveal="wait"]) .disc { scale: 0; }
    :global([data-reveal="in"]) .disc { animation: rs-pop 480ms calc(200ms + var(--d)) var(--ease-spring) backwards; }
  }
  @keyframes -global-rs-flow { from { translate: 0 0; } to { translate: calc(100% - 6px) 0; } }
  @keyframes -global-rs-pop { from { scale: 0; } }
</style>
