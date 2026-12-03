<!-- A help mark (@platform/ui InfoTip) for one label, its sentence read from the copy file (help.ts) by the label's
     text and the page. Without children: a "?" after the thing it explains. With children: the dotted-word form,
     the words themselves the trigger (badges, chart labels drawn in HTML). No sentence, no mark. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import InfoTip from '@platform/ui/components/tips/InfoTip.svelte';
  import { page } from '$app/state';
  import { helpFor, helpPage } from '$lib/helpFor';
  let { label, key, side = 'top', children }: { label: string; key?: string; side?: 'top' | 'bottom'; children?: Snippet } = $props();
  const e = $derived(helpFor(helpPage(page.route.id), key ?? label));
</script>

<!-- a mark inside a clickable row opens the help, not the row -->
<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
{#if e}<span class="help-w" onclick={(ev) => ev.stopPropagation()} onkeydown={(ev) => (ev.key === 'Enter' || ev.key === ' ') && ev.stopPropagation()}><InfoTip {label} text={e.say} term={e.term} {side} {children} /></span>{:else if children}{@render children()}{/if}
