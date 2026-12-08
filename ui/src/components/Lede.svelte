<!--
  Lede: the opening of a screen.
  A micro-label kicker, then a large mono figure next to a two-line headline.
  The head is in ink. The detail is in muted ink. The figure does the job of a drop cap, with data.
  Use only copy that the server composes: the screen gives the strings it got.
  Typed: on the first visit in a session, the detail line types itself.
  It types one character every 28 ms after 500 ms, with a blinking caret.
  Screen readers get the full sentence at once. Later visits and reduced motion show the full line.
  The first mention of a glossary term in head or detail gets its quick definition (Termed).
  Props: kicker, figure (a number or a short string; omit it for a text-only lede), head, detail, typed, typedKey, size.
  Hooks: [data-lede], .line (each headline line, for the line-mask reveal on entry).
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { motion } from '../motion/motion.svelte';
  import Termed from './Termed.svelte';
  let { kicker, figure, head, detail, typed = false, typedKey = 'longtail.typed', size = 'default' }: {
    kicker: string; figure?: string | number | null; head: string; detail?: string; typed?: boolean;
    /** The session key that records that the typed detail was seen. Each app or screen can use its own key. */
    typedKey?: string;
    /** hero: the figure at the hero size (96/88, 48 on hand), for the one big count of a screen. */
    size?: 'default' | 'hero';
  } = $props();
  const first = (() => { try { const seen = sessionStorage.getItem(typedKey) === '1'; sessionStorage.setItem(typedKey, '1'); return !seen; } catch { return false; } })();
  let shown = $state<number | null>(null);
  onMount(() => {
    if (!typed || !first || motion.reduced || !detail) return;
    shown = 0;
    let iv: ReturnType<typeof setInterval> | undefined;
    const start = setTimeout(() => { iv = setInterval(() => { shown = (shown ?? 0) + 1; if (shown >= (detail?.length ?? 0)) { clearInterval(iv); shown = null; } }, 28); }, 500);
    return () => { clearTimeout(start); if (iv) clearInterval(iv); };
  });
</script>

<section class="lede" class:hero={size === 'hero'} class:nofig={figure === undefined || figure === null} data-lede data-component="Lede" aria-label={kicker}>
  <p class="t-label kicker">{kicker}</p>
  {#if figure !== undefined && figure !== null}<span class="figure" aria-hidden="true">{figure}</span>{/if}
  <h2 class="head">
    {#if figure !== undefined && figure !== null}<span class="sr-only">{figure} </span>{/if}
    <span class="line"><span><Termed text={head} /></span></span>
    {#if detail}
      {#if shown !== null}<span class="line soft"><span aria-hidden="true">{detail.slice(0, shown)}<i class="caret"></i></span><span class="sr-only">{detail}</span></span>
      {:else}<span class="line soft"><span><Termed text={detail} /></span></span>{/if}
    {/if}
  </h2>
</section>

<style>
  .lede { display: grid; grid-template-columns: auto minmax(0, 1fr); column-gap: var(--size-5); align-items: start; padding-bottom: var(--size-6); }
  .lede.nofig { grid-template-columns: minmax(0, 1fr); }
  /* Desk: the lede starts with the same 2 px rule and 12 px as each BlockHead.
     Thus the first rule and kicker of the main column align with the first rule and label of the side column. */
  @media (width >= 1024px) { .lede:first-child { border-top: var(--rule-width, 1px) solid var(--rule-color, var(--border-subtle)); padding-top: var(--size-3); } }
  .kicker { grid-column: 1 / -1; margin: 0 0 10px; color: var(--fg-muted); }
  .figure { font-family: var(--font-figure); font-variant-numeric: var(--figure-numeric); font-size: var(--text-display); line-height: var(--text-display-lh); font-weight: 500; letter-spacing: var(--tracking-display); font-feature-settings: "calt" 0; }
  .head { margin: 0; max-width: 34ch; padding-top: 2px; font-size: var(--text-h1); line-height: var(--text-h1-lh); font-weight: 500; letter-spacing: var(--tracking-h1); text-wrap: pretty; }
  .line { display: block; }
  .line > span { display: block; }
  .soft { color: var(--fg-muted); }
  .caret { display: inline-block; width: 2px; height: 1.05em; margin-left: 2px; vertical-align: -0.12em; background: var(--fg); animation: caret-blink 1s step-end infinite; }
  .hero .figure { font-size: var(--text-hero); line-height: var(--text-hero-lh); letter-spacing: var(--tracking-hero); }
  @media (prefers-reduced-motion: reduce) { .caret { animation: none; } }
  @keyframes -global-caret-blink { 50% { opacity: 0; } }
  @media (width < 1024px) {
    .lede { column-gap: 14px; padding-bottom: var(--size-5); }
    .figure { font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); }
    .hero .figure { font-size: var(--text-hero-hand); line-height: var(--text-hero-hand-lh); }
    .head { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); }
  }
</style>
