<!--
  /guide/styles (guide/study, 11 Oct 2026): a review page for the operator, not a screen. Three candidate directions
  for the Guide's pictures, each drawing the same four scenes, side by side, plus each direction's motion sample and
  the illustration palette. Not in the nav or the registry (it renders in the shell's legacy main) and marked noindex.
  The edition buttons switch the whole console's theme, so paper and night are judged on the real page.
-->
<script lang="ts">
  import { scenes, directions } from '#lib/screens/guide/study/directions';
  import { theme } from '#lib/theme.svelte';

  const ramps = ['sand', 'sage', 'slate', 'plum', 'red', 'skin'];
  const singles = ['ink', 'paper', 'ground', 'floor', 'light', 'shadow'];
</script>

<svelte:head><meta name="robots" content="noindex, nofollow" /></svelte:head>

<article class="study" data-study>
  <header class="head">
    <p class="kicker">Guide · style study</p>
    <h1 class="title">Three ways to draw the Guide</h1>
    <p class="lede">The same four scenes in three directions. Pick one to build out; the others are thrown away. Every colour is an illustration token, so night is the same drawing re-lit, not a second drawing.</p>
    <div class="editions" role="group" aria-label="Edition">
      <button type="button" class="ed" aria-pressed={theme.resolved === 'paper'} onclick={() => theme.set('paper')}>Paper</button>
      <button type="button" class="ed" aria-pressed={theme.resolved === 'night'} onclick={() => theme.set('night')}>Night</button>
    </div>
  </header>

  <section class="dirs" aria-label="Directions">
    {#each directions as d (d.id)}
      <div class="dir" data-direction={d.id}>
        <p class="kicker">{d.kicker}</p>
        <h2 class="name">{d.name}</h2>
        <p class="about">{d.about}</p>
      </div>
    {/each}
  </section>

  {#each scenes as s (s.id)}
    <section class="scene" data-scene={s.id} aria-labelledby="scene-{s.id}">
      <div class="scene-head">
        <h2 class="scene-title" id="scene-{s.id}">{s.title}</h2>
        <p class="scene-line">{s.line}</p>
      </div>
      <div class="row">
        {#each directions as d (d.id)}
          {@const Art = d.scenes[s.id]}
          <figure class="plate" data-plate="{d.id}-{s.id}">
            {#if Art}<Art />{/if}
            <figcaption class="cap">{d.name}</figcaption>
          </figure>
        {/each}
      </div>
    </section>
  {/each}

  <section class="scene" data-scene="motion" aria-labelledby="scene-motion">
    <div class="scene-head">
      <h2 class="scene-title" id="scene-motion">Motion</h2>
      <p class="scene-line">The deep dive, idling. Each direction moves in its own way; with reduced motion on, every sample holds still.</p>
    </div>
    <div class="row">
      {#each directions as d (d.id)}
        {@const Live = d.live}
        <figure class="plate" data-live-plate={d.id}>
          {#if Live}<Live />{/if}
          <figcaption class="cap">{d.name}: {d.motion}</figcaption>
        </figure>
      {/each}
    </div>
  </section>

  <section class="scene" aria-labelledby="scene-palette">
    <div class="scene-head">
      <h2 class="scene-title" id="scene-palette">Palette</h2>
      <p class="scene-line">Five muted ramps and three skin tones, each ramp a highlight, a base and a shade. The red is the console’s own danger red and stays reserved for what stops or rejects.</p>
    </div>
    <div class="swatches">
      {#each ramps as r (r)}
        <div class="ramp"><span class="sw" data-sw="{r}-1"></span><span class="sw" data-sw="{r}-2"></span><span class="sw" data-sw="{r}-3"></span><span class="sw-name">{r}</span></div>
      {/each}
      {#each singles as r (r)}
        <div class="ramp"><span class="sw" data-sw={r}></span><span class="sw-name">{r}</span></div>
      {/each}
    </div>
  </section>
</article>

<style>
  .study { padding: var(--size-8) 0 var(--size-16); }
  .head { max-width: 760px; margin-bottom: var(--size-8); }
  .kicker { margin: 0 0 var(--size-2); font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); letter-spacing: var(--tracking-label); text-transform: uppercase; color: var(--fg-muted); }
  .title { margin: 0 0 var(--size-3); font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); font-weight: 500; color: var(--fg); }
  .lede { margin: 0 0 var(--size-4); font-size: var(--text-body); line-height: var(--text-body-lh); color: var(--fg-muted); }
  .editions { display: inline-flex; gap: var(--size-1); padding: 3px; border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .ed { min-height: 32px; padding: 0 var(--size-4); border: 0; border-radius: var(--radius-pill); background: transparent; color: var(--fg-muted); font: inherit; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); cursor: pointer; }
  .ed[aria-pressed="true"] { background: var(--fg); color: var(--bg-app); }
  .ed:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .dirs, .row { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-6); }
  .dirs { padding-bottom: var(--size-6); border-bottom: 1px solid var(--border-subtle); }
  .name { margin: 0 0 var(--size-2); font-size: var(--text-h1); line-height: var(--text-h1-lh); font-weight: 500; color: var(--fg); }
  .about { margin: 0; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); color: var(--fg-muted); }
  .scene { padding: var(--size-8) 0; border-bottom: 1px solid var(--border-subtle); }
  .scene-head { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-4); margin-bottom: var(--size-4); }
  .scene-title { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; color: var(--fg); }
  .scene-line { margin: 0; font-size: var(--text-secondary); line-height: var(--text-secondary-lh); color: var(--fg-muted); }
  .plate { margin: 0; min-width: 0; }
  .plate :global(.illo) { border-radius: var(--radius-lg); background: var(--bg-app); }
  .cap { margin-top: var(--size-2); font-size: var(--text-label); line-height: var(--text-label-lh); color: var(--fg-muted); }
  .swatches { display: flex; flex-wrap: wrap; gap: var(--size-4) var(--size-6); }
  .ramp { display: flex; align-items: center; gap: 2px; }
  .sw { width: 32px; height: 32px; border-radius: var(--radius-md); }
  .ramp .sw:first-child { border-radius: var(--radius-md) 0 0 var(--radius-md); }
  .ramp .sw:nth-last-child(2) { border-radius: 0 var(--radius-md) var(--radius-md) 0; }
  .ramp .sw:only-of-type { border-radius: var(--radius-md); box-shadow: inset 0 0 0 1px var(--border-subtle); }
  .sw-name { margin-left: var(--size-2); font-family: var(--font-mono); font-size: var(--text-micro); line-height: var(--text-micro-lh); color: var(--fg-muted); }
  .sw[data-sw="sand-1"] { background: var(--illo-sand-1); } .sw[data-sw="sand-2"] { background: var(--illo-sand-2); } .sw[data-sw="sand-3"] { background: var(--illo-sand-3); }
  .sw[data-sw="sage-1"] { background: var(--illo-sage-1); } .sw[data-sw="sage-2"] { background: var(--illo-sage-2); } .sw[data-sw="sage-3"] { background: var(--illo-sage-3); }
  .sw[data-sw="slate-1"] { background: var(--illo-slate-1); } .sw[data-sw="slate-2"] { background: var(--illo-slate-2); } .sw[data-sw="slate-3"] { background: var(--illo-slate-3); }
  .sw[data-sw="plum-1"] { background: var(--illo-plum-1); } .sw[data-sw="plum-2"] { background: var(--illo-plum-2); } .sw[data-sw="plum-3"] { background: var(--illo-plum-3); }
  .sw[data-sw="red-1"] { background: var(--illo-red-1); } .sw[data-sw="red-2"] { background: var(--illo-red-2); } .sw[data-sw="red-3"] { background: var(--illo-red-3); }
  .sw[data-sw="skin-1"] { background: var(--illo-skin-1); } .sw[data-sw="skin-2"] { background: var(--illo-skin-2); } .sw[data-sw="skin-3"] { background: var(--illo-skin-3); }
  .sw[data-sw="ink"] { background: var(--illo-ink); } .sw[data-sw="paper"] { background: var(--illo-paper); } .sw[data-sw="ground"] { background: var(--illo-ground); }
  .sw[data-sw="floor"] { background: var(--illo-floor); } .sw[data-sw="light"] { background: var(--illo-light); } .sw[data-sw="shadow"] { background: var(--illo-shadow); }
  @media (width < 1024px) {
    .dirs, .row { grid-template-columns: minmax(0, 1fr); gap: var(--size-6); }
    .title { font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: 0; }
  }
</style>
