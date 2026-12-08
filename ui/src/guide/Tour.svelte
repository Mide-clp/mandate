<!--
  Tour: "A tour of the pages" on a Guide. One pop-out card (PopCard) for each screen.
  The card shows the screen name as the figure, its one job as the line, and a small picture if the app gives one
  (the pic snippet).
  A card opens into the full note: what the screen shows, what to do there, the words on it, and a button to the screen.
  Each word is a link into the glossary. The link closes the card first.
  Screens marked detail (reached from another screen) follow below a second heading.
  The tour teaches with words and pictures, not key chips.
  The chord of a page ("or press G H") prints only when keys are on (the showKeys prop, else ui.showKeys; off by default).
  Props: pages (TourPage[]), named (term slug to its name, for the word links), showKeys, and the words: kicker
  (default for the kicker of a card), todoHeading, wordsHeading, moreHeading, openLabel(page), orPress; snippet pic(page).
  Hooks: [data-component="Tour"], [data-pop={id}] through PopCard, [data-tour-word].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import PopCard from '../components/PopCard.svelte';
  import Button from '../components/Button.svelte';
  import Kbd from '../components/Kbd.svelte';
  import type { TourPage } from './types';
  import { ui } from '../context/ui.svelte';

  let { pages, named = {}, kicker = 'Page', todoHeading = 'What to do there', wordsHeading = 'Words on this page', moreHeading = 'And the pages they lead to',
    openLabel = (p: TourPage) => `Open ${p.name}`, orPress = 'or press', pic, showKeys }: {
    pages: TourPage[]; named?: Record<string, string>; showKeys?: boolean; kicker?: string; todoHeading?: string; wordsHeading?: string; moreHeading?: string;
    openLabel?: (p: TourPage) => string; orPress?: string; pic?: Snippet<[TourPage]>;
  } = $props();
  let open = $state<Record<string, boolean>>({});
  const keysOn = $derived(showKeys ?? ui.showKeys);
  const main = $derived(pages.filter((p) => !p.detail));
  const more = $derived(pages.filter((p) => p.detail));
</script>

{#snippet card(p: TourPage, i: number)}
  <PopCard id={`tour-${p.id}`} kicker={p.kicker ?? kicker} line={p.line} title={p.name} {i} bind:open={() => open[p.id] ?? false, (v) => (open[p.id] = v)}>
    {#snippet figure()}<span class="fig">{p.name}</span>{/snippet}
    {#snippet viz()}{#if pic}<div class="pic">{@render pic(p)}</div>{/if}{/snippet}
    {#snippet detail()}
      <div class="note">
        {#if p.shows}<p class="shows">{p.shows}</p>{/if}
        {#if p.todo?.length}
          <h3 class="t-label h">{todoHeading}</h3>
          <ul class="todo">{#each p.todo as t (t)}<li>{t}</li>{/each}</ul>
        {/if}
        {#if p.words?.length}
          <h3 class="t-label h">{wordsHeading}</h3>
          <p class="words">
            {#each p.words as w (w)}<a class="word" href={`#term-${w}`} data-tour-word={w} onclick={() => (open[p.id] = false)}>{named[w] ?? w}</a>{/each}
          </p>
        {/if}
        {#if p.href}
          <div class="go">
            <Button variant="primary" size="md" href={p.href}>{openLabel(p)}</Button>
            {#if p.chord && keysOn}<span class="t-secondary muted">{orPress} <Kbd keys={p.chord} /></span>{/if}
          </div>
        {/if}
      </div>
    {/snippet}
  </PopCard>
{/snippet}

<div class="tour" data-component="Tour">
  <div class="desk">{#each main as p, i (p.id)}{@render card(p, i % 3)}{/each}</div>
  {#if more.length}
    <h3 class="sub t-label">{moreHeading}</h3>
    <div class="desk">{#each more as p, i (p.id)}{@render card(p, i % 3)}{/each}</div>
  {/if}
</div>

<style>
  .tour { display: grid; gap: var(--size-6); }
  .desk { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-6); }
  @media (width < 1280px) { .desk { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (width < 640px) { .desk { grid-template-columns: minmax(0, 1fr); } }
  .sub { margin: var(--size-4) 0 0; padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); color: var(--fg-muted); }
  .fig { display: block; font-family: var(--font-sans); letter-spacing: var(--tracking-display); overflow-wrap: anywhere; }
  @media (width < 1024px) { .fig { font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); } }
  .pic { display: block; height: 176px; pointer-events: none; }
  .note { display: grid; gap: var(--size-3); }
  .shows { margin: 0; font-family: var(--font-text); font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); text-wrap: pretty; }
  .h { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .todo { display: grid; gap: var(--size-2); margin: 0; padding: 0 0 0 var(--size-5); }
  .words { display: flex; flex-wrap: wrap; gap: var(--size-2); margin: 0; }
  .word { display: inline-flex; align-items: center; height: var(--control-sm); padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-pill); color: var(--fg); text-decoration: none; cursor: pointer; }
  @media (hover: hover) { .word:hover { border-color: var(--fg); } }
  .go { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); margin-top: var(--size-3); }
  .muted { color: var(--fg-muted); }
</style>
