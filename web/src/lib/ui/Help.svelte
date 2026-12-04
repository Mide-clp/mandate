<!-- A help mark (@platform/ui InfoTip) for one label, its sentence read from the copy file (help.ts) by the label's
     text and the page. Without children: a "?" after the thing it explains. With children (a status, a badge, a word
     in a sentence): the children stay plain words, never a control, and the "?" mark sits beside them, the two kept
     together as one unit (.hb); the bubble keeps clear of both (cross-check finding 5, the prototype's attachHelp).
     Inside a link or button the children get no mark (a mark is never put inside another control). No sentence, no
     mark. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import InfoTip from '@platform/ui/components/tips/InfoTip.svelte';
  import { page } from '$app/state';
  import { helpFor, helpPage } from '$lib/helpFor';
  let { label, key, side = 'top', children }: { label: string; key?: string; side?: 'top' | 'bottom'; children?: Snippet } = $props();
  const e = $derived(helpFor(helpPage(page.route.id), key ?? label));
  let unit = $state<HTMLElement | null>(null);
  let inside = $state(false);
  $effect(() => {
    inside = !!unit?.parentElement?.closest('a, button, summary, label, [role="button"]');
  });
  const stop = (ev: Event) => ev.stopPropagation();
  const stopKey = (ev: KeyboardEvent) => (ev.key === 'Enter' || ev.key === ' ') && ev.stopPropagation();
</script>

<!-- a mark inside a clickable row opens the help, not the row -->
<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
{#if children}
  {#if e}<span class="hb" bind:this={unit}>{@render children()}{#if !inside}<span class="help-w" onclick={stop} onkeydown={stopKey}><InfoTip {label} text={e.say} term={e.term} {side} protect={unit} /></span>{/if}</span>{:else}{@render children()}{/if}
{:else if e}<span class="help-w" onclick={stop} onkeydown={stopKey}><InfoTip {label} text={e.say} term={e.term} {side} /></span>{/if}
