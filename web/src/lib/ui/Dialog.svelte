<!-- The dialog: 16 radius, floating shadow, a Literata title, actions with the safe choice first and focused.
     A bottom sheet under 1024. Escape and the scrim close it; focus stays inside and returns where it came from. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { onMount, tick } from 'svelte';
  import Icon from './Icon.svelte';
  let { kicker = 'Mandate', title, onclose, children, actions }: { kicker?: string; title: string; onclose: () => void; children: Snippet; actions?: Snippet } = $props();
  let box: HTMLDivElement;
  let back: Element | null = null;

  onMount(() => {
    back = document.activeElement;
    tick().then(() => {
      const first = box.querySelector<HTMLElement>('.acts button, .acts a') ?? box.querySelector<HTMLElement>('button, a, input');
      first?.focus();
    });
    return () => {
      if (back instanceof HTMLElement) back.focus();
    };
  });

  function keydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopPropagation();
      onclose();
      return;
    }
    if (e.key !== 'Tab') return;
    const f = Array.from(box.querySelectorAll<HTMLElement>('button:not([disabled]), a[href], input, [tabindex="0"]'));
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
<div class="scrim" onclick={(e) => e.target === e.currentTarget && onclose()} onkeydown={keydown}>
  <div class="dlg" role="dialog" aria-modal="true" aria-label={title} bind:this={box}>
    <div class="bar"><span>{kicker}</span><button aria-label="Close" onclick={onclose}><Icon name="cross" /></button></div>
    <div class="pad">
      <h2>{title}</h2>
      {@render children()}
      {#if actions}<div class="acts">{@render actions()}</div>{/if}
    </div>
  </div>
</div>
