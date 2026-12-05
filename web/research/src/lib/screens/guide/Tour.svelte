<!--
  Tour: "A tour of the pages" on the Guide. One pop-out card per page (PopCard, unchanged): the page's name as the
  figure, one line on what it is for, and a picture of the corner of the Guide's workshop that page is about (Money:
  the budget jar and the bill check; Watchlists: binoculars before the board of coins you follow), drawn from the same
  things and people as the film (kit/Pic.svelte). The pictures are still; the card itself lifts on hover.
  A card opens into the full note: what the page shows, what to do there, the words on it (each a link into the
  glossary below, which closes the card first) and a button to the page itself. The seven sidebar pages come first,
  then the pages they lead to.
  Props: named (slug to term name, for the word links).
  Hooks: [data-pop={id}] via PopCard, [data-tour-word].
-->
<script lang="ts">
  import PopCard from '#lib/components/PopCard.svelte';
  import Button from '#lib/components/Button.svelte';
  import Kbd from '#lib/components/Kbd.svelte';
  import Pic from './kit/Pic.svelte';
  import { tour as pages, type TourPage } from './pages';

  let { named }: { named: Record<string, string> } = $props();
  let open = $state<Record<string, boolean>>(Object.fromEntries(pages.map((p) => [p.id, false])));
  const main = pages.filter((p) => !p.detail);
  const more = pages.filter((p) => p.detail);
</script>

{#snippet card(p: TourPage, i: number)}
  <PopCard id={`tour-${p.id}`} kicker={p.kicker} line={p.line} title={p.name} {i} bind:open={open[p.id]}>
    {#snippet figure()}<span class="fig">{p.name}</span>{/snippet}
    {#snippet viz()}<div class="pic" data-tour-pic={p.pic}><Pic name={p.pic} grain /></div>{/snippet}
    {#snippet detail()}
      <div class="note">
        <p class="shows">{p.shows}</p>
        <h3 class="t-label h">What to do there</h3>
        <ul class="todo">{#each p.todo as t (t)}<li>{t}</li>{/each}</ul>
        {#if p.words.length}
          <h3 class="t-label h">Words on this page</h3>
          <p class="words">
            {#each p.words as w (w)}<a class="word" href={`#term-${w}`} data-tour-word={w} onclick={() => (open[p.id] = false)}>{named[w] ?? w}</a>{/each}
          </p>
        {/if}
        <div class="go">
          <Button variant="primary" size="md" href={p.path} orb>{p.detail && !p.own ? `Open ${p.name.toLowerCase()} pages` : `Open ${p.name}`}</Button>
          {#if p.chord}<span class="t-secondary muted">or press <Kbd keys={p.chord} /></span>{/if}
        </div>
      </div>
    {/snippet}
  </PopCard>
{/snippet}

<div class="tour" data-component="Tour">
  <div class="desk">{#each main as p, i (p.id)}{@render card(p, i % 3)}{/each}</div>
  <h3 class="sub t-label">And the pages they lead to</h3>
  <div class="desk">{#each more as p, i (p.id)}{@render card(p, i % 3)}{/each}</div>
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
  .shows { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); text-wrap: pretty; }
  .h { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .todo { display: grid; gap: var(--size-2); margin: 0; padding: 0 0 0 var(--size-5); }
  .words { display: flex; flex-wrap: wrap; gap: var(--size-2); margin: 0; }
  .word { display: inline-flex; align-items: center; height: 28px; padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-pill); color: var(--fg); text-decoration: none; cursor: pointer; }
  @media (hover: hover) { .word:hover { border-color: var(--fg); } }
  .word:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .go { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); margin-top: var(--size-3); }
  .muted { color: var(--fg-muted); }
</style>
