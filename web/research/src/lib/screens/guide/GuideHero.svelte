<!--
  GuideHero: the Guide's front page (after Home's Mainframe hero). A kicker, the headline at hero size, one plain
  line, then the six parts of the guide as pills (the first ink with its arrow orb), and the guide's numbers. On the
  right, the Guide's workshop in three stages (kit/HeroScene.svelte): Found, Researched and Your call, one coin making
  the trip in a calm loop that runs only while the hero is in view; a numbered legend under it names the three stages.
  Decorative: every word the picture implies is said in the text. Reduced motion: the picture holds still.
  Props: stats ({ n, label }[]), parts ({ href, label }[]).
-->
<script lang="ts">
  import Glyph from '#lib/components/Glyph.svelte';
  import HeroScene from './kit/HeroScene.svelte';
  import { motion } from '#lib/motion.svelte';
  let { stats, parts }: { stats: { n: number | string; label: string }[]; parts: { href: string; label: string }[] } = $props();

  let pic = $state<HTMLElement>();
  let seen = $state(false);
  let hidden = $state(false);
  $effect(() => {
    if (!pic) return;
    const io = new IntersectionObserver(([e]) => { seen = e.isIntersecting; }, { threshold: 0.25 });
    io.observe(pic);
    const vis = () => { hidden = document.hidden; };
    document.addEventListener('visibilitychange', vis);
    return () => { io.disconnect(); document.removeEventListener('visibilitychange', vis); };
  });
  const stages = [
    { word: 'Found', line: 'listed by a data source' },
    { word: 'Researched', line: 'checked, screened, approved, argued' },
    { word: 'Your call', line: 'add to the watchlist or reject' },
  ] as const;
</script>

<section class="hero" aria-labelledby="guide-h" data-component="GuideHero">
  <div class="copy">
    <p class="t-label kicker">The guide</p>
    <h2 id="guide-h" class="head">How it works, in plain words.</h2>
    <p class="lede">What Mandate does with a coin from the moment it is listed to the moment you decide, what every page is for, and what every word means.</p>
    <nav class="pills" aria-label="Parts of the guide">
      {#each parts as p, i (p.href)}
        <a class="pill" class:primary={i === 0} href={p.href} style:--i={i}><span class="lbl">{p.label}</span>{#if i === 0}<span class="orb" aria-hidden="true"><Glyph name="arrow-down-right" /></span>{/if}</a>
      {/each}
    </nav>
    <dl class="stats">
      {#each stats as s (s.label)}<div><dt class="t-label">{s.label}</dt><dd class="t-data">{s.n}</dd></div>{/each}
    </dl>
  </div>
  <figure class="pic" bind:this={pic} aria-hidden="true">
    <HeroScene play={seen && !hidden && !motion.reduced} />
    <ol class="legend">
      {#each stages as s, i (s.word)}<li><span class="t-data">0{i + 1}</span> <b>{s.word}</b> <span class="t-caption">{s.line}</span></li>{/each}
    </ol>
  </figure>
</section>

<style>
  .hero { position: relative; display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); padding: var(--size-6) 0 var(--size-4); }
  @media (width >= 1024px) { .hero { grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); align-items: center; padding-top: var(--size-8); } }
  .copy { display: grid; gap: var(--size-4); min-width: 0; align-content: start; }
  .kicker { margin: 0; color: var(--fg-muted); }
  .head { margin: 0; max-width: 12ch; font-size: var(--text-hero); line-height: var(--text-hero-lh); letter-spacing: var(--tracking-hero); font-weight: 500; text-wrap: balance; }
  .lede { margin: 0; max-width: 46ch; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); color: var(--fg-muted); text-wrap: pretty; }
  .pills { display: flex; flex-wrap: wrap; gap: var(--size-2); margin-top: var(--size-2); }
  .pill { position: relative; isolation: isolate; overflow: hidden; display: inline-flex; align-items: center; gap: var(--size-3); height: 40px; padding: 0 var(--size-5); border: 1px solid var(--border); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); font-size: var(--text-body); text-decoration: none; white-space: nowrap; cursor: pointer; }
  .pill::before { content: ""; position: absolute; inset: 0; z-index: -1; background: var(--fg); scale: 0 1; transform-origin: right; }
  .pill:hover::before, .pill:focus-visible::before { scale: 1 1; transform-origin: left; }
  .pill:hover, .pill:focus-visible { color: var(--bg-app); border-color: var(--fg); }
  .pill:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .pill.primary { padding-right: 4px; background: var(--fg); color: var(--bg-app); border-color: var(--fg); }
  .pill.primary::before { background: var(--solid); }
  .pill.primary:hover, .pill.primary:focus-visible { color: var(--solid-contrast); }
  .orb { display: grid; place-items: center; width: 32px; height: 32px; border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); }
  .stats { display: flex; flex-wrap: wrap; gap: var(--size-6); margin: var(--size-4) 0 0; }
  .stats div { display: grid; gap: 2px; }
  .stats dt { color: var(--fg-muted); }
  .stats dd { margin: 0; font-size: var(--text-h1); line-height: var(--text-h1-lh); font-weight: 500; }

  .pic { display: grid; gap: var(--size-3); margin: 0; min-width: 0; }
  .legend { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-3); margin: 0; padding: var(--size-3) 0 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .legend li { display: grid; gap: 2px; align-content: start; }
  .legend b { font-weight: 500; font-size: var(--text-body); line-height: var(--text-body-lh); }
  .legend .t-data, .legend .t-caption { color: var(--fg-muted); }

  @media (prefers-reduced-motion: no-preference) {
    .pill::before { transition: scale 260ms var(--ease-enter); }
    .orb { transition: translate 260ms var(--ease-enter); }
    .pill.primary:hover .orb { translate: -3px 0; }
    .pill { animation: pill-rise 400ms calc(300ms + var(--i) * 50ms) var(--ease-enter) both; }
    .head { animation: guide-rise 700ms 80ms var(--ease-studio) both; }
    .pic { animation: guide-lift 700ms 200ms var(--ease-studio) both; }
  }
  @media (width < 1024px) {
    .head { font-size: var(--text-hero-hand); line-height: var(--text-hero-hand-lh); }
    .lede { font-size: var(--text-body); line-height: var(--text-body-lh); letter-spacing: 0; }
    .legend { grid-template-columns: minmax(0, 1fr); gap: var(--size-2); }
    .legend li { grid-template-columns: auto auto minmax(0, 1fr); align-items: baseline; column-gap: var(--size-2); }
  }
</style>
