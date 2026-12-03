<!--
  Term: a word the console uses in its own sense, with a one-line plain definition one hover, tap or Enter away.
  The word keeps its place in the sentence with a dotted underline; the popover (InfoPopover, so it works on touch
  and from the keyboard) names the term, gives the glossary's definition (context/glossary: each console sets its own words
  with setGlossary) and links to the term's page when it has one (href, or the term's first place). The underline draws solid under the pointer.
  Props: slug (a glossary slug or one of a term's other names), href (the More link), moreLabel (its words, given the
  term; default "Amount in All terms", the glossary's shared name), children (the words as they appear; defaults to the term).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import InfoPopover from './tips/InfoPopover.svelte';
  import { glossary } from '../context/glossary.svelte';
  let { slug, href, moreLabel = (term: string) => `${term} in All terms`, children }: { slug: string; href?: string; moreLabel?: (term: string) => string; children?: Snippet } = $props();
  const entry = $derived(glossary.find(slug));
  /** Where "More" points: the prop, the term's first place, or nothing. */
  const more = $derived(href ?? entry?.where?.[0]?.href);
</script>

{#if entry}<InfoPopover>{#snippet trigger(tp)}<button {...tp} type="button" class="term" data-term={slug} aria-label={`${entry.term}: what it means`}>{#if children}{@render children()}{:else}{entry.term}{/if}</button>{/snippet}<span class="def" data-term-def={slug}><span class="t-label k">{entry.term}</span><span class="t-secondary s">{entry.def}</span>{#if more}<a class="u t-secondary" href={more}>{moreLabel(entry.term)}</a>{/if}</span></InfoPopover>{:else if children}{@render children()}{/if}

<style>
  /* Inline in running text: inherits the sentence's type; only the dotted rule says there is more. */
  .term { display: inline; padding: 0; border: 0; background: none; font: inherit; color: inherit; text-align: inherit; text-decoration: underline dotted; text-decoration-thickness: 1px; text-underline-offset: 0.18em; text-decoration-color: var(--fg-muted); cursor: pointer; }
  @media (hover: hover) { .term:hover { text-decoration-style: solid; text-decoration-color: currentColor; } }
  .def { display: grid; gap: var(--size-1); max-width: 300px; }
  .k { color: var(--fg-muted); }
  .s { color: var(--fg); }
</style>
