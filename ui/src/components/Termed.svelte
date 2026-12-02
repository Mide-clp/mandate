<!--
  Termed: running text in which the first mention of each glossary term on the page becomes a <Term> (a dotted
  underline with its plain definition). Server-composed sentences pass through untouched otherwise; a later mention
  of a term the page already explained stays plain, so a page never turns into a field of underlines.
  Shared by platform/ui (decision D23): the terms are the console's own (setGlossary); setTipSlugs narrows them.
  Props: text.
-->
<script lang="ts">
  import { onDestroy } from 'svelte';
  import Term from './Term.svelte';
  import { claimTerm, releaseTerms, tipPhrases } from './term-claims.svelte';
  let { text }: { text: string } = $props();
  const me = Symbol('termed');
  onDestroy(() => releaseTerms(me));
  const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  // The console's glossary may arrive after mount; no phrases means plain text (an empty pattern would match nothing useful).
  const phrases = $derived(tipPhrases());
  const re = $derived(phrases.length ? new RegExp(`\\b(${phrases.map((p) => esc(p.m)).join('|')})\\b`, 'i') : null);
  /** The text split at the first claimable mention of each term. */
  const parts = $derived.by(() => {
    const out: { text: string; slug?: string }[] = [];
    let rest = text;
    // eslint-disable-next-line svelte/prefer-svelte-reactivity -- local to the derived
    const done = new Set<string>();
    while (rest) {
      const m = re?.exec(rest);
      if (!m) { out.push({ text: rest }); break; }
      const hit = phrases.find((p) => p.m === m[1].toLowerCase());
      const slug = hit?.slug;
      const take = !!slug && !done.has(slug) && claimTerm(slug, me);
      if (take && slug) done.add(slug);
      out.push({ text: rest.slice(0, m.index) }, take ? { text: m[1], slug } : { text: m[1] });
      rest = rest.slice(m.index + m[1].length);
    }
    return out.filter((p) => p.text);
  });
</script>

{#each parts as p, i (i)}{#if p.slug}<Term slug={p.slug}>{p.text}</Term>{:else}{p.text}{/if}{/each}
