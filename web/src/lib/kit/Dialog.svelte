<!-- A dialog. It has a box because it floats. Escape and the scrim close it.
     Focus stays inside, and goes back to its start when the dialog closes. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { onMount, tick } from 'svelte';
  import Icon from './Icon.svelte';
  let { title, onclose, children }: { title: string; onclose: () => void; children: Snippet } = $props();
  let box: HTMLDivElement;

  onMount(() => {
    const back = document.activeElement;
    tick().then(() => (box.querySelector<HTMLElement>('.acts button:not([disabled]), .acts a, .wl button:not([disabled])') ?? box.querySelector<HTMLElement>('button'))?.focus());
    return () => {
      if (back instanceof HTMLElement) back.focus();
    };
  });

  function keydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation();
      return onclose();
    }
    if (e.key !== 'Tab') return;
    const f = Array.from(box.querySelectorAll<HTMLElement>('button:not([disabled]), a[href], input'));
    if (!f.length) return;
    const i = f.indexOf(document.activeElement as HTMLElement);
    if (e.shiftKey && i <= 0) {
      f[f.length - 1].focus();
      e.preventDefault();
    } else if (!e.shiftKey && i === f.length - 1) {
      f[0].focus();
      e.preventDefault();
    }
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="scrim open" onclick={onclose}></div>
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="dlg" role="dialog" aria-modal="true" aria-label={title} bind:this={box} onkeydown={keydown} tabindex="-1">
  <button class="x" aria-label="Close" onclick={onclose}><Icon name="cross" /></button>
  <h2>{title}</h2>
  {@render children()}
</div>
