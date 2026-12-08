<!--
  Feature: one illustrated section of a Guide ("You stay in charge" items, "What you can do" use-case cards).
  Desk: the picture and the words side by side. The picture alternates left and right down the part.
  Hand: the picture first, then the words.
  The picture is a snippet from the app (a detail view from the construction drawing, in the design language of the app).
  On desk, it sticks next to the words.
  Where the app has figures for it, the live snippet prints them (LiveFigures).
  Text can have {figure} marks. fill() replaces them with the live figures.
  Props: f (GuideFeature), i (its place in the part, for the side), live (a Live or a figures map for fill),
  openLabel(label) (the words on each "where" link; default "Open <label>"), wordsLabel (default "Words here:"),
  idPrefix (default "guide-"); snippets picture, live (named liveBlock).
  Hooks: [data-feature={id}], [data-side].
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Glyph from '../components/Glyph.svelte';
  import { reveal } from '../motion/reveal';
  import { fill, type Live, type Figures } from './live.svelte';
  import type { GuideFeature } from './types';

  let { f, i = 0, live = {}, openLabel = (l: string) => `Open ${l}`, wordsLabel = 'Words here:', idPrefix = 'guide-', picture, liveBlock }: {
    f: GuideFeature; i?: number; live?: Live | Figures; openLabel?: (label: string) => string; wordsLabel?: string; idPrefix?: string;
    picture?: Snippet<[GuideFeature]>; liveBlock?: Snippet<[GuideFeature]>;
  } = $props();
  const hid = $derived(`${idPrefix}${f.id}-h`);
</script>

<article class="feature" class:no-pic={!picture} data-component="Feature" data-feature={f.id} data-side={i % 2 ? 'right' : 'left'} id={`${idPrefix}${f.id}`} aria-labelledby={hid} {@attach reveal(0)}>
  {#if picture}<div class="pic">{@render picture(f)}</div>{/if}
  <div class="words">
    <p class="kicker t-label">{f.kicker}</p>
    <h3 class="name" id={hid}>{f.title}</h3>
    <p class="line">{fill(f.line, live)}</p>
    {#each f.body ?? [] as b (b)}<p class="body">{fill(b, live)}</p>{/each}
    {#if f.points?.length}
      <ul class="points">
        {#each f.points as p (p.label)}<li><b>{p.label}</b> <span>{fill(p.text, live)}</span></li>{/each}
      </ul>
    {/if}
    {#if liveBlock}{@render liveBlock(f)}{/if}
    {#if f.where?.length}
      <ul class="tags">
        {#each f.where as w (w.href)}<li class="tag"><a href={w.href}><Glyph name="arrow-up-right" />{openLabel(w.label)}</a></li>{/each}
      </ul>
    {/if}
    {#if f.words?.length}
      <p class="wds t-caption">{wordsLabel}
        {#each f.words as w (w.slug)}<a class="link" href={`#term-${w.slug}`}>{w.label}</a>{/each}
      </p>
    {/if}
  </div>
</article>

<style>
  .feature { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-6); align-items: start; padding-top: var(--size-8); border-top: 1px solid var(--border-subtle); scroll-margin-top: calc(var(--layout-topbar) + var(--size-4)); }
  @media (width >= 1024px) {
    .feature:not(.no-pic) { grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); gap: var(--size-10); }
    .feature:not(.no-pic)[data-side="right"] { grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); }
    .feature[data-side="right"] .pic { order: 2; }
    .pic { position: sticky; top: calc(var(--layout-topbar) + var(--size-6)); }
  }
  .pic { min-width: 0; }
  .words { display: grid; gap: var(--size-3); align-content: start; }
  .kicker { margin: 0; color: var(--fg-muted); }
  .name { margin: 0; font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); font-weight: 500; text-wrap: balance; }
  .line { margin: 0; max-width: 44ch; font-family: var(--font-text); font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); text-wrap: pretty; }
  .body { margin: 0; max-width: 60ch; font-family: var(--font-text); color: var(--fg-muted); text-wrap: pretty; }
  .points { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 200px), 1fr)); gap: var(--size-2) var(--size-4); margin: var(--size-1) 0 0; padding: 0; list-style: none; }
  .points li { display: grid; gap: 2px; padding-left: var(--size-3); border-left: 2px solid var(--rule-color, var(--border-subtle)); }
  .points b { font-weight: 500; }
  .points span { color: var(--fg-muted); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .tags { display: flex; flex-wrap: wrap; gap: var(--size-2); margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .tag a { display: inline-flex; align-items: center; gap: var(--size-1); height: var(--control-sm); padding: 0 var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); color: var(--fg); text-decoration: none; cursor: pointer; font-size: var(--text-secondary); }
  @media (hover: hover) { .tag a:hover { border-color: var(--fg); } }
  .wds { display: flex; flex-wrap: wrap; gap: 2px var(--size-3); margin: 0; color: var(--fg-muted); }
  .wds .link { display: inline-flex; align-items: center; min-height: var(--size-6); color: var(--fg); text-decoration: underline; text-decoration-color: var(--border); text-underline-offset: 3px; cursor: pointer; }
  @media (width < 1024px) {
    .name { font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); }
    .line { font-size: var(--text-body); line-height: var(--text-body-lh); letter-spacing: 0; }
  }
  @media (prefers-reduced-motion: no-preference) {
    .feature:global([data-reveal="in"]) { animation: guide-rise 600ms var(--ease-studio) backwards; }
  }
  @keyframes -global-guide-rise { from { opacity: 0; transform: perspective(800px) translateY(18px) rotateX(10deg); } }
</style>
