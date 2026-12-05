<!--
  Term: a word the console uses in its own sense, with a one-line plain definition one hover, tap or Enter away.
  The word keeps its place in the sentence with a dotted underline; the popover (InfoPopover, so it works on touch
  and from the keyboard) names the term, gives the glossary's definition (lib/copy/glossary, the Guide's own words)
  and links to its section in the Guide (/guide#term-<slug>). The underline draws solid under the pointer.
  Props: slug (a glossary slug or one of a term's other names), children (the words as they appear; defaults to the term).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import InfoPopover from './tips/InfoPopover.svelte';
  import { termFor, guideHref } from '#lib/copy/glossary';
  let { slug, children }: { slug: string; children?: Snippet } = $props();
  const entry = $derived(termFor(slug));
</script>

{#if entry}<InfoPopover>{#snippet trigger(tp)}<button {...tp} type="button" class="term" data-term={slug} aria-label={`${entry.term}: what it means`}>{#if children}{@render children()}{:else}{entry.term}{/if}</button>{/snippet}<span class="def" data-term-def={slug}><span class="t-label k">{entry.term}</span><span class="t-secondary s">{entry.def}</span><a class="u t-secondary" href={guideHref(entry)}>More in the Guide</a></span></InfoPopover>{:else if children}{@render children()}{/if}

<style>
  /* Inline in running text: inherits the sentence's type; only the dotted rule says there is more. */
  .term { display: inline; padding: 0; border: 0; background: none; font: inherit; color: inherit; text-align: inherit; text-decoration: underline dotted; text-decoration-thickness: 1px; text-underline-offset: 0.18em; text-decoration-color: var(--fg-muted); cursor: pointer; }
  @media (hover: hover) { .term:hover { text-decoration-style: solid; text-decoration-color: currentColor; } }
  .def { display: grid; gap: var(--size-1); max-width: 300px; }
  .k { color: var(--fg-muted); }
  .s { color: var(--fg); }
</style>
