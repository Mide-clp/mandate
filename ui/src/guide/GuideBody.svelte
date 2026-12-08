<!--
  GuideBody: the parts of a Guide page, in the order of the app.
  Each part starts with a numbered editorial head: the part number in mono, its title at display size and one plain line.
  Then the body snippet of the part follows.
  The usual order: How it is built (a PlateStepper), You stay in charge and What you can do (Feature),
  A tour of the pages (Tour), Words you will see (Glossary), Where the data comes from (Attribution and the
  words of the app), Keys (Keys). Live figures are inside features (LiveFigures). All words come from the app.
  Deep links: /guide#term-<slug> (or one of the other names of the term) runs onterm(slug) first.
  Thus the app can clear a glossary filter that hides the word.
  Then it scrolls the entry into view and marks it for a short time.
  The same occurs on each hash change, so word links anywhere on the page go to their entry.
  For two seconds after a deep link, the entry stays in view while the page above it settles (live figures arrive).
  If the reader scrolls, this stops.
  Props: parts ({ n?, id, title, line?, body }[]), onterm(slug).
  Hooks: [data-component="GuideBody"]. The section ids are the ids of the parts.
-->
<script lang="ts" module>
  import type { Snippet } from 'svelte';
  export type GuidePart = { n?: string; id: string; title: string; line?: string; body: Snippet };
</script>
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { rise } from '../motion/rise';

  let { parts, onterm }: { parts: GuidePart[]; onterm?: (slug: string) => void | Promise<void> } = $props();

  let root = $state<HTMLDivElement>();
  async function land() {
    const id = decodeURIComponent(location.hash.slice(1));
    if (!id.startsWith('term-')) return;
    await onterm?.(id.slice(5));
    await tick();
    const el = document.getElementById(id)?.closest<HTMLElement>('[data-term]') ?? document.getElementById(id);
    if (!el) return;
    el.dataset.reveal = 'in';
    el.scrollIntoView({ block: 'center', behavior: 'auto' });
    hold(el);
    delete el.dataset.flash;
    void el.offsetWidth;
    el.dataset.flash = '';
    setTimeout(() => { delete el.dataset.flash; }, 1400);
  }
  let release = () => {};
  function hold(el: HTMLElement) {
    release();
    if (!root || typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(() => el.scrollIntoView({ block: 'center', behavior: 'auto' }));
    ro.observe(root);
    const evs = ['wheel', 'touchstart', 'keydown', 'pointerdown'];
    const stop = () => { ro.disconnect(); clearTimeout(t); for (const e of evs) removeEventListener(e, stop); };
    const t = setTimeout(stop, 2000);
    for (const e of evs) addEventListener(e, stop, { passive: true });
    release = stop;
  }
  onMount(() => { void land(); addEventListener('hashchange', land); return () => { release(); removeEventListener('hashchange', land); }; });
</script>

<div class="body" data-component="GuideBody" bind:this={root}>
  {#each parts as p (p.id)}
    <section class="part" id={p.id} aria-labelledby={`${p.id}-h`}>
      <header class="ph" {@attach rise(0)}>
        {#if p.n}<span class="n t-data">{p.n}</span>{/if}
        <h2 id={`${p.id}-h`} class="title">{p.title}</h2>
        {#if p.line}<p class="line">{p.line}</p>{/if}
      </header>
      {@render p.body()}
    </section>
  {/each}
</div>

<style>
  .body { display: grid; grid-template-columns: minmax(0, 1fr); gap: calc(var(--space-section) * 2); }
  .part { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); scroll-margin-top: calc(var(--layout-topbar) + var(--size-4)); }
  .ph { display: grid; grid-template-columns: auto minmax(0, 1fr); column-gap: var(--size-5); align-items: baseline; padding-top: var(--size-3); border-top: var(--rule-width, 1px) solid var(--rule-color, var(--border-subtle)); }
  .n { color: var(--fg-muted); font-size: var(--text-h1); line-height: var(--text-h1-lh); }
  .title { grid-column: 2; margin: 0; font-size: var(--text-display); line-height: var(--text-display-lh); letter-spacing: var(--tracking-display); font-weight: 500; }
  .line { grid-column: 2; margin: var(--size-3) 0 0; max-width: 56ch; color: var(--fg-muted); font-family: var(--font-text); font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); }
  @media (prefers-reduced-motion: no-preference) {
    .ph:global([data-rise="in"]) { animation: guide-rise 700ms var(--ease-studio) backwards; }
  }
  @keyframes -global-guide-rise { from { opacity: 0; transform: perspective(800px) translateY(18px) rotateX(10deg); } }
  @media (width < 1024px) {
    .ph { grid-template-columns: minmax(0, 1fr); }
    .title, .line { grid-column: 1; }
    .line { font-size: var(--text-body); line-height: var(--text-body-lh); letter-spacing: 0; }
    .title { font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); }
    .n { font-size: var(--text-body); line-height: var(--text-body-lh); }
  }
</style>
