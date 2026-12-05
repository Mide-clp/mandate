<!--
  GuideBody: the four parts of the Guide under the hero, each opening with a numbered editorial head (the part's
  number in mono, its title at display size, one plain line). 01 How it works (the film, then the scroll story),
  02 You stay in charge and 03 Finding and following (illustrated features, features.ts, with live figures),
  04 A tour of the pages, 05 Words you will see, 06 Keys. Section ids (stable, for links and an On this page list):
  how-it-works, the-film, in-charge, following, tour, words, keys, and guide-<feature id> for each feature.
  Deep links: /guide#term-<slug>, or one of the term's other names (aliasesOf), clears a filter that would
  hide the word, scrolls it into view and marks it for a moment; the same runs on every hash change, so the word
  links in the tour, the story and the film's transcript land on their entry.
  Props: none (the data is the guide's own).
-->
<script lang="ts">
  import { onMount, tick, type Snippet } from 'svelte';
  import { shortcutRows } from '#lib/nav/shortcuts.svelte';
  import { rise } from '#lib/motion/rise';
  import Journey from './Journey.svelte';
  import Tour from './Tour.svelte';
  import Glossary from './Glossary.svelte';
  import Keys from './Keys.svelte';
  import Film from './film/Film.svelte';
  import Feature from './Feature.svelte';
  import { featureParts, type Part } from './features';
  import { useLive } from './live.svelte';
  import { stages } from './journey';
  import { terms, termGroups, slugOf, matchTerms, termFor } from '#lib/copy/glossary';

  const live = useLive();
  let q = $state('');
  let view = $state<'topic' | 'az'>('topic');
  const named = Object.fromEntries(terms.map((t) => [slugOf(t), t.term]));

  async function land() {
    const id = decodeURIComponent(location.hash.slice(1));
    if (!id.startsWith('term-')) return;
    const t = termFor(id.slice(5));
    if (!t) return;
    if (q && !matchTerms(terms, q).includes(t)) q = '';
    await tick();
    const el = document.getElementById(`term-${slugOf(t)}`);
    if (!el) return;
    el.dataset.reveal = 'in';
    el.scrollIntoView({ block: 'center', behavior: 'auto' });
    hold(el);
    delete el.dataset.flash;
    void el.offsetWidth;
    el.dataset.flash = '';
    setTimeout(() => { delete el.dataset.flash; }, 1400);
  }
  // The live figures above the glossary arrive a moment after the page, and each one that lands makes the page taller
  // above the word; for two seconds after a deep link the word is kept in view as the page settles, unless you scroll.
  let release = () => {};
  function hold(el: HTMLElement) {
    release();
    if (!root) return;
    const ro = new ResizeObserver(() => el.scrollIntoView({ block: 'center', behavior: 'auto' }));
    ro.observe(root);
    const stop = () => { ro.disconnect(); clearTimeout(t); for (const e of ['wheel', 'touchstart', 'keydown', 'pointerdown']) removeEventListener(e, stop); };
    const t = setTimeout(stop, 2000);
    for (const e of ['wheel', 'touchstart', 'keydown', 'pointerdown']) addEventListener(e, stop, { passive: true });
    release = stop;
  }
  let root = $state<HTMLDivElement>();
  onMount(() => { land(); addEventListener('hashchange', land); return () => { release(); removeEventListener('hashchange', land); }; });

  // The keys: the shortcut sheet's own rows, less the one that is listed but not wired yet (Toggle read).
  const keyRows = shortcutRows;
  const keyGroups = [
    { id: 'Navigate', line: 'Press G, let go, then the letter, within a second.' },
    { id: 'Command bar', line: 'Jump anywhere, find an asset, or run an action.' },
    { id: 'Lists', line: 'Move through any list without the mouse.' },
    { id: 'Action items', line: 'Decide the rows waiting on Home.' },
    { id: 'Global', line: 'Work on every page.' },
  ];
  const pageKeys = [
    { group: 'On a page', label: 'Focus on the picture, and leave it', keys: ['f', 'esc'] },
    { group: 'On a page', label: 'Flip between the case for and against (Home)', keys: ['a'] },
    { group: 'On a page', label: 'Step through the items on a picture', keys: ['[', ']'] },
    { group: 'On a page', label: 'Compare two assets (Research)', keys: ['c'] },
  ];
</script>

{#snippet part(n: string, id: string, title: string, line: string, body: Snippet)}
  <section class="part" {id} aria-labelledby={`${id}-h`}>
    <header class="ph" {@attach rise(0)}>
      <span class="n t-data">{n}</span>
      <h2 id={`${id}-h`} class="title">{title}</h2>
      <p class="line">{line}</p>
    </header>
    {@render body()}
  </section>
{/snippet}

{#snippet how()}
  <Film />
  <Journey {stages} />
{/snippet}
{#snippet features(p: Part)}
  <div class="features">{#each p.features as f, i (f.id)}<Feature {f} {i} live={live.current} />{/each}</div>
{/snippet}
{#snippet pages()}<Tour {named} />{/snippet}
{#snippet words()}<Glossary {terms} groups={termGroups} bind:q bind:view />{/snippet}
{#snippet keys()}
  <Keys rows={[...keyRows, ...pageKeys]} groups={[...keyGroups, { id: 'On a page', line: 'Inside the pictures most pages open with.' }]}
    note="Letter keys do nothing while you type in a field or while a panel is open, and you can switch them off in Settings. Shortcuts with Cmd or Ctrl always work." />
{/snippet}

<div class="body" data-component="GuideBody" bind:this={root}>
  {@render part('01', 'how-it-works', 'How it works', 'Follow one coin from the moment it is listed to the moment you decide. Watch the film, or scroll the story.', how)}
  {#each featureParts as p (p.id)}
    {#snippet body()}{@render features(p)}{/snippet}
    {@render part(p.n, p.id, p.title, p.line, body)}
  {/each}
  {@render part('04', 'tour', 'A tour of the pages', 'One card per page: what it shows and what to do there. Open a card for the detail.', pages)}
  {@render part('05', 'words', 'Words you will see', 'Every term the console uses, in plain words, with where you will meet it.', words)}
  {@render part('06', 'keys', 'Keys', 'The keyboard shortcuts. Try one: its key sinks as you press it.', keys)}
</div>

<style>
  .body { display: grid; grid-template-columns: minmax(0, 1fr); gap: calc(var(--space-section) * 2); }
  .features { display: grid; gap: var(--size-12); }
  .part { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); scroll-margin-top: 64px; }
  .ph { display: grid; grid-template-columns: auto minmax(0, 1fr); column-gap: var(--size-5); align-items: baseline; padding-top: var(--size-3); border-top: 2px solid var(--fg); }
  .n { color: var(--fg-muted); font-size: var(--text-h1); line-height: var(--text-h1-lh); }
  .title { margin: 0; font-size: var(--text-display); line-height: var(--text-display-lh); letter-spacing: var(--tracking-display); font-weight: 500; }
  .line { grid-column: 2; margin: var(--size-3) 0 0; max-width: 56ch; color: var(--fg-muted); font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); }
  @media (prefers-reduced-motion: no-preference) {
    .ph:global([data-rise="wait"]) { opacity: 0; }
    .ph:global([data-rise="in"]) { animation: guide-rise 700ms var(--ease-studio) backwards; }
  }
  @media (width < 1024px) {
    .ph { grid-template-columns: minmax(0, 1fr); }
    .line { grid-column: 1; font-size: var(--text-body); line-height: var(--text-body-lh); letter-spacing: 0; }
    .title { font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); }
    .n { font-size: var(--text-body); line-height: var(--text-body-lh); }
  }
</style>
