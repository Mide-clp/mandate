<!--
  Glossary: "Words you will see" on a Guide. It shows each term that the app shows, grouped by topic or from A to Z.
  It has an instant filter. Each typed word must start a word in the term, in its other names or in its definition.
  A letter rail goes to the first word for that letter.
  Each term has a deep link (/guide#term-<slug>). Its other names are also anchors.
  Each entry gives, as links, the places in the app where the word shows.
  Before GuideBody scrolls to a deep-linked term, it clears a filter that hides the term.
  Entries rise in on first view. Reduced motion: they show at once.
  Props: terms (GuideTerm[]), groups (TermGroup[], topic order), q (bindable filter), view (bindable 'topic' | 'az'),
  and the words: searchLabel, placeholder, orderLabel, byTopic, aToZ, count(shown, total), railLabel, letterLabel(L),
  noMatch(q), noMatchLine, showAll, whereLabel, alsoLabel, linkLabel(term), clearLabel; snippet pic(term) (an optional
  small decorative drawing next to an entry).
  Hooks: [data-component="Glossary"], [data-term={slug}], [data-letter={L}], [data-glossary-count], [data-glossary-empty].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Glyph from '../components/Glyph.svelte';
  import { reveal } from '../motion/reveal';
  import { motion } from '../motion/motion.svelte';
  import { slugOf } from '../context/glossary.svelte';
  import { matchTerms, aliasesOf } from './glossary';
  import type { GuideTerm, TermGroup } from './types';

  let {
    terms, groups = [], q = $bindable(''), view = $bindable('topic'),
    searchLabel = 'Find a word', placeholder = 'Find a word', orderLabel = 'Order the words', byTopic = 'By topic', aToZ = 'A to Z',
    count = (shown: number, total: number) => (shown === total ? `${total} words` : `${shown} of ${total} words`),
    railLabel = 'Jump to a letter', letterLabel = (L: string) => `Words starting with ${L}`,
    noMatch = (query: string) => `No word matches "${query}".`, noMatchLine = 'Try a shorter word, or the first few letters.',
    showAll = 'Show every word', whereLabel = 'Where you see it', alsoLabel = 'also', linkLabel = (t: string) => `${t}: link to this word`,
    clearLabel = 'Clear the search', pic,
  }: {
    terms: GuideTerm[]; groups?: TermGroup[]; q?: string; view?: 'topic' | 'az';
    searchLabel?: string; placeholder?: string; orderLabel?: string; byTopic?: string; aToZ?: string; count?: (shown: number, total: number) => string;
    railLabel?: string; letterLabel?: (L: string) => string; noMatch?: (q: string) => string; noMatchLine?: string; showAll?: string;
    whereLabel?: string; alsoLabel?: string; linkLabel?: (term: string) => string; clearLabel?: string; pic?: Snippet<[GuideTerm]>;
  } = $props();

  const shown = $derived(matchTerms(terms, q));
  const byLetter = $derived.by(() => {
    const out: { letter: string; list: GuideTerm[] }[] = [];
    for (const t of [...shown].sort((a, b) => a.term.localeCompare(b.term))) {
      const L = /[a-z]/i.test(t.term[0]) ? t.term[0].toUpperCase() : '#';
      const last = out[out.length - 1];
      if (last?.letter === L) last.list.push(t); else out.push({ letter: L, list: [t] });
    }
    return out;
  });
  const byGroup = $derived.by(() => {
    const known = groups.map((g) => ({ ...g, list: shown.filter((t) => t.group === g.id) }));
    const rest = shown.filter((t) => !groups.some((g) => g.id === t.group));
    return [...known, ...(rest.length ? [{ id: 'other', label: '', line: '', list: rest }] : [])].filter((g) => g.list.length);
  });
  const LETTERS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'.split('');
  const present = $derived(new Set(byLetter.map((b) => b.letter)));

  let field = $state<HTMLInputElement>();
  function jump(L: string) {
    view = 'az';
    requestAnimationFrame(() => document.getElementById(`letter-${L}`)?.scrollIntoView({ block: 'start', behavior: motion.reduced ? 'auto' : 'smooth' }));
  }
  /** The typed words, to mark the part of a term that matched. */
  const marks = (text: string) => {
    const tokens = q.toLowerCase().split(/\s+/).filter(Boolean);
    if (!tokens.length) return [{ t: text, m: false }];
    const parts: { t: string; m: boolean }[] = [];
    const re = new RegExp(`\\b(${tokens.map((s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})`, 'gi');
    let at = 0;
    for (const m of text.matchAll(re)) { if (m.index! > at) parts.push({ t: text.slice(at, m.index), m: false }); parts.push({ t: m[0], m: true }); at = m.index! + m[0].length; }
    if (at < text.length) parts.push({ t: text.slice(at), m: false });
    return parts;
  };
</script>

{#snippet entry(t: GuideTerm, i: number)}
  <div class="entry" class:has-pic={!!pic} id={`term-${slugOf(t)}`} data-term={slugOf(t)} {@attach reveal(i % 6)}>
    <dt class="term">
      {#if pic}<span class="pic" aria-hidden="true">{@render pic(t)}</span>{/if}
      {#each aliasesOf(t) as a (a)}<span class="alias" id={`term-${a}`}></span>{/each}
      <a class="anchor" href={`#term-${slugOf(t)}`} aria-label={linkLabel(t.term)}>
        {#each marks(t.term) as p, j (j)}{#if p.m}<mark>{p.t}</mark>{:else}{p.t}{/if}{/each}
        <span class="hash" aria-hidden="true">#</span>
      </a>
      {#if t.also?.length}<span class="also t-caption">{alsoLabel} {t.also.join(', ')}</span>{/if}
    </dt>
    <dd class="def">{t.def}</dd>
    {#if t.where?.length}
      <dd class="where t-caption">
        <span class="wl">{whereLabel}</span>
        {#each t.where as w (w.href + w.label)}<a class="place" href={w.href}>{w.label}<Glyph name="arrow-up-right" /></a>{/each}
      </dd>
    {/if}
  </div>
{/snippet}

<div class="glossary" data-component="Glossary">
  <div class="tools">
    <label class="search">
      <Glyph name="search" size={20} />
      <span class="sr-only">{searchLabel}</span>
      <input bind:this={field} bind:value={q} type="search" class="t-body" {placeholder} autocomplete="off" spellcheck="false" data-glossary-search />
      {#if q}<button type="button" class="clear" aria-label={clearLabel} onclick={() => { q = ''; field?.focus(); }}><Glyph name="x" /></button>{/if}
    </label>
    <div class="views" role="radiogroup" aria-label={orderLabel}>
      <button type="button" role="radio" class="pill" aria-checked={view === 'topic'} onclick={() => (view = 'topic')}>{byTopic}</button>
      <button type="button" role="radio" class="pill" aria-checked={view === 'az'} onclick={() => (view = 'az')}>{aToZ}</button>
    </div>
    <p class="count t-secondary" aria-live="polite" data-glossary-count>{count(shown.length, terms.length)}</p>
    <nav class="rail" aria-label={railLabel}>
      {#each LETTERS as L (L)}
        {#if present.has(L)}<button type="button" class="letter t-micro" data-letter={L} onclick={() => jump(L)} aria-label={letterLabel(L)}>{L}</button>
        {:else}<span class="letter off t-micro" aria-hidden="true">{L}</span>{/if}
      {/each}
    </nav>
  </div>

  {#if !shown.length}
    <div class="empty" data-glossary-empty>
      <p class="t-heading">{noMatch(q)}</p>
      <p class="t-secondary muted">{noMatchLine}</p>
      <button type="button" class="pill" onclick={() => { q = ''; field?.focus(); }}>{showAll}</button>
    </div>
  {:else if view === 'topic'}
    {#each byGroup as g (g.id)}
      <section class="group" aria-labelledby={g.label ? `grp-${g.id}` : undefined}>
        {#if g.label}
          <header class="gh">
            <h3 id={`grp-${g.id}`} class="gname">{g.label}</h3>
            {#if g.line}<p class="t-secondary muted">{g.line}</p>{/if}
            <span class="t-data n">{g.list.length}</span>
          </header>
        {/if}
        <dl class="list">{#each g.list as t, i (t.term)}{@render entry(t, i)}{/each}</dl>
      </section>
    {/each}
  {:else}
    {#each byLetter as b (b.letter)}
      <section class="group" aria-labelledby={`letter-${b.letter}`}>
        <header class="gh"><h3 id={`letter-${b.letter}`} class="gname big">{b.letter}</h3><span class="t-data n">{b.list.length}</span></header>
        <dl class="list">{#each b.list as t, i (t.term)}{@render entry(t, i)}{/each}</dl>
      </section>
    {/each}
  {/if}
</div>

<style>
  .glossary { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-6); }
  .tools { position: sticky; top: var(--layout-topbar); z-index: 2; display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3) var(--size-4); padding: var(--size-3) 0; background: var(--bg-app); border-bottom: 1px solid var(--border-subtle); }
  .search { position: relative; display: flex; align-items: center; gap: var(--size-2); flex: 1 1 320px; min-width: 0; height: var(--control-lg); padding: 0 var(--size-2) 0 var(--size-4); border: 1px solid var(--fg); border-radius: var(--radius-pill); background: var(--bg-app); cursor: text; }
  .search:focus-within { outline: 2px solid var(--ring); outline-offset: 2px; }
  .search input { flex: 1; min-width: 0; height: 100%; border: 0; background: transparent; color: var(--fg); outline: none; }
  .search input::placeholder { color: var(--fg-muted); }
  .search input::-webkit-search-cancel-button { display: none; }
  .clear { display: grid; place-items: center; width: var(--control-md); height: var(--control-md); border: 0; border-radius: var(--radius-pill); background: transparent; color: var(--fg-muted); cursor: pointer; }
  @media (hover: hover) { .clear:hover { color: var(--fg); } }
  .views { display: inline-flex; gap: var(--size-1); padding: 3px; border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); }
  .pill { position: relative; display: inline-flex; align-items: center; height: var(--control-md); padding: 0 var(--size-4); border: 1px solid transparent; border-radius: var(--radius-pill); background: transparent; color: var(--fg); font: inherit; white-space: nowrap; cursor: pointer; }
  .pill::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: currentColor; opacity: 0; pointer-events: none; }
  @media (hover: hover) { .pill:hover::after { opacity: var(--layer-hover); } }
  .pill[aria-checked="true"] { background: var(--fg); color: var(--bg-app); }
  .empty .pill { border-color: var(--fg); margin-top: var(--size-3); }
  .count { margin: 0 0 0 auto; color: var(--fg-muted); }

  .rail { flex-basis: 100%; display: flex; flex-wrap: wrap; gap: 2px; }
  .letter { display: grid; place-items: center; min-width: var(--control-sm); height: var(--control-sm); border: 0; border-radius: var(--radius-pill); background: transparent; color: var(--fg); cursor: pointer; }
  @media (hover: hover) { .letter:not(.off):hover { background: var(--fg); color: var(--bg-app); } }
  .letter:not(.off) { box-shadow: inset 0 0 0 1px var(--border-subtle); }
  .letter.off { color: var(--fg-muted); cursor: default; text-decoration: line-through; text-decoration-color: var(--border-subtle); }

  .group { display: grid; gap: var(--size-3); }
  .gh { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-4); align-items: baseline; padding-top: var(--size-3); border-top: var(--rule-width, 1px) solid var(--rule-color, var(--border-subtle)); }
  .gh p { grid-column: 1; margin: 0; }
  .gh .n { grid-column: 2; grid-row: 1; color: var(--fg-muted); }
  .gname { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; }
  .gname.big { font-family: var(--font-figure); font-size: var(--text-display); line-height: var(--text-display-lh); }
  .muted { color: var(--fg-muted); }
  .list { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: 0 var(--size-6); margin: 0; }
  .entry { position: relative; display: grid; align-content: start; gap: var(--size-1); padding: var(--size-4) 0 var(--size-5); border-bottom: 1px solid var(--border-subtle); scroll-margin-top: 180px; }
  .entry::before { content: ""; position: absolute; left: calc(var(--size-3) * -1); top: var(--size-4); bottom: var(--size-5); width: 2px; background: var(--fg); scale: 1 0; transform-origin: top; }
  .entry:target::before, .entry:global([data-flash])::before { scale: 1 1; }
  .entry.has-pic { padding-right: 84px; }
  .pic { position: absolute; right: 0; top: var(--size-4); display: block; width: 72px; height: 72px; pointer-events: none; }
  .term { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-2); }
  .anchor { position: relative; color: var(--fg); font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; text-decoration: none; cursor: pointer; }
  .hash { margin-left: 4px; color: var(--fg-muted); font-family: var(--font-ui); font-size: var(--text-secondary); opacity: 0; }
  .anchor:hover .hash, .anchor:focus-visible .hash { opacity: 1; }
  mark { background: var(--bg-mark); color: var(--fg); border-radius: var(--radius-xs); }
  .also { color: var(--fg-muted); }
  .alias { position: absolute; top: 0; }
  .def { margin: 0; max-width: 60ch; font-family: var(--font-text); text-wrap: pretty; }
  .where { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-1) var(--size-2); margin: var(--size-2) 0 0; color: var(--fg-muted); }
  .wl { margin-right: var(--size-1); }
  .place { display: inline-flex; align-items: center; gap: 2px; height: var(--size-6); padding: 0 var(--size-2) 0 10px; border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); color: var(--fg); text-decoration: none; cursor: pointer; }
  .place :global(.glyph) { width: 12px; height: 12px; }
  @media (hover: hover) { .place:hover { border-color: var(--fg); } }

  @media (prefers-reduced-motion: no-preference) {
    .entry::before { transition: scale 280ms var(--ease-studio); }
    .hash { transition: opacity var(--motion-fast) var(--ease-in-place); }
    .pill::after { transition: opacity var(--motion-fast) var(--ease-in-place); }
    .entry:global([data-reveal="in"]) { animation: guide-rise 520ms calc(var(--i, 0) * 50ms) var(--ease-studio) backwards; }
    .entry:global([data-flash]) { animation: guide-flash 1200ms var(--ease-in-place) both; }
  }
  @keyframes -global-guide-rise { from { opacity: 0; transform: perspective(800px) translateY(18px) rotateX(10deg); } }
  @keyframes -global-guide-flash { 0%, 40% { background: var(--bg-mark); } 100% { background: transparent; } }

  @media (width < 1024px) {
    .tools { position: static; }
    .rail { flex-wrap: nowrap; overflow-x: auto; scrollbar-width: none; margin: 0 calc(var(--space-gutter) * -1); padding: 0 var(--space-gutter); }
    .rail::-webkit-scrollbar { display: none; }
    .letter { min-width: var(--control-md); height: var(--control-md); flex: none; }
    .count { flex-basis: 100%; margin: 0; }
    .anchor { font-size: var(--text-body); line-height: var(--text-body-lh); }
  }
</style>
