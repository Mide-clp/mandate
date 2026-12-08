<!--
  Term: a word that the app uses with its own meaning. A hover, tap or Enter shows a plain one-line definition.
  The word stays in its place in the sentence, with a dotted underline.
  The popover is an InfoPopover, so it works on touch and from the keyboard.
  The popover names the term and gives the glossary definition (context/glossary: each app sets its words with setGlossary).
  It links to the page of the term when it has one (href, or the first place of the term).
  The underline becomes solid below the pointer.
  Props: slug (a glossary slug or one of the other names of a term), href (the More link), moreLabel (its words, given
  the term; default "Amount in All terms", the shared name of the glossary), children (the words as they appear;
  default: the term).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import InfoPopover from './tips/InfoPopover.svelte';
  import { glossary } from '../context/glossary.svelte';
  let { slug, href, moreLabel = (term: string) => `${term} in All terms`, children }: { slug: string; href?: string; moreLabel?: (term: string) => string; children?: Snippet } = $props();
  const entry = $derived(glossary.find(slug));
  /** The target of "More": the prop, the first place of the term, or nothing. */
  const more = $derived(href ?? entry?.where?.[0]?.href);
</script>

{#if entry}<InfoPopover>{#snippet trigger(tp)}<button {...tp} type="button" class="term" data-term={slug} aria-label={`${entry.term}: what it means`}>{#if children}{@render children()}{:else}{entry.term}{/if}</button>{/snippet}<span class="def" data-term-def={slug}><span class="t-label k">{entry.term}</span><span class="t-secondary s">{entry.def}</span>{#if more}<a class="u t-secondary" href={more}>{moreLabel(entry.term)}</a>{/if}</span></InfoPopover>{:else if children}{@render children()}{/if}

<style>
  /* Inline in text: it uses the type of the sentence. Only the dotted rule shows that there is more. */
  .term { display: inline; padding: 0; border: 0; background: none; font: inherit; color: inherit; text-align: inherit; text-decoration: underline dotted; text-decoration-thickness: 1px; text-underline-offset: 0.18em; text-decoration-color: var(--fg-muted); cursor: pointer; }
  @media (hover: hover) { .term:hover { text-decoration-style: solid; text-decoration-color: currentColor; } }
  .def { display: grid; gap: var(--size-1); max-width: 300px; }
  .k { color: var(--fg-muted); }
  .s { color: var(--fg); }
</style>
