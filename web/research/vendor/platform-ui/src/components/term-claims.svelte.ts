/**
 * Termed's bookkeeping (platform/ui, decision D23; from the research console's copy/term-claims and the glossary's
 * tipPhrases). First occurrence per page: a term gets its quick tip the first time it appears on a page, not every
 * time. Each Termed claims the slugs it wraps when it mounts and gives them back when it unmounts.
 * The phrases come from the console's glossary (setGlossary): each term's name and other names longer than three
 * letters, with a plural, longest first. A console can narrow which terms tip with setTipSlugs.
 */
import { glossary, slugOf } from '../context/glossary.svelte';

// eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never rendered
const owners = new Map<string, symbol>();
export const claimTerm = (slug: string, owner: symbol) => {
  const o = owners.get(slug);
  if (!o) { owners.set(slug, owner); return true; }
  return o === owner;
};
export const releaseTerms = (owner: symbol) => { for (const [k, v] of owners) if (v === owner) owners.delete(k); };

let only: Set<string> | null = null;
/** Limit the tipped terms to these slugs (null: every glossary term). */
export const setTipSlugs = (slugs: string[] | null) => { only = slugs ? new Set(slugs) : null; };

export const tipPhrases = (): { slug: string; m: string }[] =>
  glossary.terms.flatMap((t) => {
    const slug = slugOf(t);
    if (only && !only.has(slug)) return [];
    const names = [t.term, ...(t.also ?? [])].map((n) => n.toLowerCase()).filter((n) => n.length > 3);
    return [...new Set([...names, ...names.map((n) => `${n}s`)])].map((m) => ({ slug, m }));
  }).sort((a, b) => b.m.length - a.m.length);
