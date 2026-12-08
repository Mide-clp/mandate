<!--
  RollingFigure: a figure whose changed digits roll.
  When the text changes (a new price from the stream), only the characters that are different roll in.
  They roll up when the number increases and down when it decreases, over 280 ms.
  The cell gets the highlighter flash one time (flashOnChange).
  The flash does not occur in the first second, two times in one second, or with reduced motion.
  Each character keeps its own slot, if the length changes or not. Thus the width changes only as much as the text.
  Reduced motion: the text changes in place.
  Props: text (the formatted figure), value (the number, for the direction), class.
  Hooks: [data-component="RollingFigure"], [data-roll].
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import { flashOnChange } from '../motion/flash';
  import { motion } from '../motion/motion.svelte';
  let { text, value = null, class: cls = '' }: { text: string; value?: number | null; class?: string } = $props();

  let prevText = untrack(() => text);
  let prevValue = untrack(() => value);
  let root = $state<HTMLElement>();
  const chars = $derived([...text]);

  $effect(() => {
    const t = text, v = value;
    if (t === prevText) return;
    const up = v !== null && prevValue !== null ? v >= prevValue : true;
    const old = [...prevText];
    prevText = t; prevValue = v;
    if (motion.reduced || !root) return;
    queueMicrotask(() => {
      root?.querySelectorAll<HTMLElement>('[data-roll]').forEach((el, i) => {
        if (old[i] === t[i]) return;
        el.animate([{ transform: `translateY(${up ? '70%' : '-70%'})`, opacity: 0 }, { transform: 'none', opacity: 1 }], { duration: 280, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' });
      });
    });
  });
</script>

<span bind:this={root} class={`roll ${cls}`} data-component="RollingFigure" use:flashOnChange={text}><span class="sr-only">{text}</span>
  {#each chars as c, i (i)}<span data-roll aria-hidden="true">{c}</span>{/each}
</span>

<style>
  .roll { display: inline-flex; overflow: hidden; vertical-align: bottom; }
  .roll > span[data-roll] { display: inline-block; white-space: pre; }
</style>
