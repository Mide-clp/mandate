<!--
  Feature: one illustrated section of the Guide's newer parts (features.ts). Desk: the picture and the words side by
  side, the picture alternating left and right down the part; hand: the picture first, then the words. The picture is
  a scene from scenes/ in the Guide's workshop style, in the same framed window as the scroll story (ink rule, the
  Newsprint hard shadow), playing while in view (scenes/play.ts); under reduced motion it is one still that tells the
  whole story. Where the mandate has figures for it, a "Right now" block prints them read live (LiveFigures); a
  figure that cannot be read is never guessed.
  Props: f (Feature), i (its place in the part, for the side), live (the Guide's live figures).
  Hooks: [data-feature={id}], [data-scene={scene}] on the picture window, [data-live={block}].
-->
<script lang="ts">
  import Glyph from '#lib/components/Glyph.svelte';
  import { reveal } from '#lib/motion/reveal';
  import Scene from './scenes/Scene.svelte';
  import LiveFigures from './LiveFigures.svelte';
  import { fill, type Live } from './live.svelte';
  import type { Feature } from './features';

  let { f, i, live }: { f: Feature; i: number; live: Live } = $props();
</script>

<article class="feature" data-feature={f.id} data-side={i % 2 ? 'right' : 'left'} id={`guide-${f.id}`} aria-labelledby={`guide-${f.id}-h`} {@attach reveal(0)}>
  <div class="pic">
    <Scene name={f.scene} {live} />
  </div>
  <div class="words">
    <p class="kicker t-label">{f.kicker}</p>
    <h3 class="name" id={`guide-${f.id}-h`}>{f.title}</h3>
    <p class="line">{fill(f.line, live.fig)}</p>
    {#each f.body as b (b)}<p class="body">{fill(b, live.fig)}</p>{/each}
    {#if f.points}
      <ul class="points">
        {#each f.points as p (p.label)}<li><b>{p.label}</b> <span>{p.text}</span></li>{/each}
      </ul>
    {/if}
    {#if f.live}<LiveFigures block={f.live} {live} />{/if}
    <ul class="tags">
      {#each f.where as w (w.href)}
        <li class="tag"><a href={w.href}><Glyph name="arrow-up-right" />Open {w.label}</a></li>
      {/each}
    </ul>
    {#if f.words.length}
      <p class="wds t-caption">Words here:
        {#each f.words as w (w.slug)}<a class="link" href={`#term-${w.slug}`}>{w.label}</a>{/each}
      </p>
    {/if}
  </div>
</article>

<style>
  .feature { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-6); align-items: start; padding-top: var(--size-8); border-top: 1px solid var(--border-subtle); scroll-margin-top: 64px; }
  @media (width >= 1024px) {
    .feature { grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); gap: var(--size-10); }
    .feature[data-side="right"] { grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); }
    .feature[data-side="right"] .pic { order: 2; }
    .pic { position: sticky; top: calc(var(--layout-topbar) + var(--size-6)); }
  }
  .words { display: grid; gap: var(--size-3); align-content: start; }
  .kicker { margin: 0; color: var(--fg-muted); }
  .name { margin: 0; font-size: var(--text-display-hand); line-height: var(--text-display-hand-lh); letter-spacing: var(--tracking-display); font-weight: 500; text-wrap: balance; }
  .line { margin: 0; max-width: 44ch; font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); text-wrap: pretty; }
  .body { margin: 0; max-width: 60ch; color: var(--fg-muted); text-wrap: pretty; }
  .points { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 200px), 1fr)); gap: var(--size-2) var(--size-4); margin: var(--size-1) 0 0; padding: 0; list-style: none; }
  .points li { display: grid; gap: 2px; padding-left: var(--size-3); border-left: 2px solid var(--fg); }
  .points b { font-weight: 500; }
  .points span { color: var(--fg-muted); font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .tags { display: flex; flex-wrap: wrap; gap: var(--size-2); margin: var(--size-2) 0 0; padding: 0; list-style: none; }
  .tag a { display: inline-flex; align-items: center; gap: 4px; height: 28px; padding: 0 var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-pill); color: var(--fg); text-decoration: none; cursor: pointer; font-size: var(--text-secondary); }
  @media (hover: hover) { .tag a:hover { border-color: var(--fg); } }
  .tag a:focus-visible, .wds .link:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .wds { display: flex; flex-wrap: wrap; gap: 2px var(--size-3); margin: 0; color: var(--fg-muted); }
  .wds .link { color: var(--fg); text-decoration: underline; text-decoration-color: var(--border); text-underline-offset: 3px; cursor: pointer; }
  @media (width < 1024px) {
    .name { font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); }
    .line { font-size: var(--text-body); line-height: var(--text-body-lh); letter-spacing: 0; }
  }
  @media (prefers-reduced-motion: no-preference) {
    .feature:global([data-reveal="wait"]) { opacity: 0; }
    .feature:global([data-reveal="in"]) { animation: guide-rise 600ms var(--ease-studio) both; }
  }
</style>
