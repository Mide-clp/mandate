<!--
  GainStory: shows the parts of the book in plain words (for example, a portfolio).
  A split bar of up to three parts: the money put in, the open gain and the banked gain.
  The open gain is hatched, because it changes with each price. The banked gain is solid.
  Each segment has its label and figure below it. Then one sentence gives the numbers of the book.
  A loss gets no width. Its label still shows it, in the loss colour and with its sign.
  The bar grows from the left one time on first view. Reduced motion: it draws at once.
  The app gives the figures already formatted in its unit (for example, SOL) and the sentence.
  children (cards below it) are optional.
  Props: parts ({ id: 'in' | 'paper' | 'banked', label, value (number, for the width), text (the printed figure) }[]),
  sentence, children.
  Hooks: [data-component="GainStory"], [data-split], [data-seg="in|paper|banked"].
-->
<script lang="ts" module>
  export type GainPart = { id: 'in' | 'paper' | 'banked'; label: string; value: number; text: string };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { reveal } from '../motion/reveal';
  let { parts, sentence, children }: { parts: GainPart[]; sentence?: string; children?: Snippet } = $props();
  const shares = $derived.by(() => {
    const sum = parts.reduce((s, p) => s + Math.max(0, p.value), 0) || 1;
    return parts.map((p) => ({ ...p, share: Math.max(0, p.value) / sum }));
  });
</script>

<div class="story" data-component="GainStory">
  <figure class="split" data-split {@attach reveal(0)}>
    <div class="bar" aria-hidden="true">
      {#each shares as p (p.id)}<i class="seg" data-seg={p.id} style:flex-grow={p.share}></i>{/each}
    </div>
    <figcaption class="labels">
      {#each shares as p (p.id)}
        <span class="lab" data-seg={p.id}>
          <span class="t-label">{#if p.id !== 'in'}<i class="sw {p.id}"></i>{/if}{p.label}</span>
          <span class="t-data" class:upc={p.id !== 'in' && p.value > 0} class:down={p.id !== 'in' && p.value < 0}>{p.text}</span>
        </span>
      {/each}
    </figcaption>
  </figure>
  {#if sentence}<p class="t-body sentence">{sentence}</p>{/if}
  {@render children?.()}
</div>

<style>
  .story { display: grid; gap: var(--size-4); padding-top: var(--size-3); }
  p { margin: 0; }
  .upc { color: var(--fg-success); } .down { color: var(--fg-danger); }
  .split { margin: 0; display: grid; gap: var(--size-2); }
  .bar { display: flex; gap: 3px; height: 28px; transform-origin: left; }
  .seg { flex-basis: 0; min-width: 4px; }
  .seg[data-seg="in"] { background: var(--fg); }
  .seg[data-seg="paper"] { background: repeating-linear-gradient(45deg, var(--fg-success) 0 2px, transparent 2px 6px); box-shadow: inset 0 0 0 1px var(--fg-success); }
  .seg[data-seg="banked"] { background: var(--fg-success); }
  .labels { display: flex; flex-wrap: wrap; gap: var(--size-2) var(--size-8); }
  .lab { display: grid; gap: 2px; }
  .lab .t-label { display: inline-flex; align-items: center; gap: 6px; color: var(--fg-muted); }
  .sw { width: 10px; height: 10px; display: inline-block; }
  .sw.paper { background: repeating-linear-gradient(45deg, var(--fg-success) 0 2px, transparent 2px 4px); box-shadow: inset 0 0 0 1px var(--fg-success); }
  .sw.banked { background: var(--fg-success); }
  .sentence { max-width: 72ch; }
  @media (prefers-reduced-motion: no-preference) { .split:global([data-reveal="in"]) .bar { animation: gain-grow 500ms var(--ease-enter) both; } }
  @keyframes -global-gain-grow { from { scale: 0 1; } }
</style>
