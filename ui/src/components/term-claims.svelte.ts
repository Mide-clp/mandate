/**
 * The bookkeeping for Termed (tipPhrases).
 * Rule: a term gets its quick tip the first time it is on a page, not each time.
 * Each Termed claims the slugs that it wraps on mount and releases them on unmount.
 * The phrases come from the glossary of the app (setGlossary).
 * They are the name and the other names of each term that are longer than three letters, with a plural, longest first.
 * An app can make the set of tipped terms smaller with setTipSlugs.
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
/** Limits the tipped terms to these slugs (null: all glossary terms). */
export const setTipSlugs = (slugs: string[] | null) => { only = slugs ? new Set(slugs) : null; };

export const tipPhrases = (): { slug: string; m: string }[] =>
  glossary.terms.flatMap((t) => {
    const slug = slugOf(t);
    if (only && !only.has(slug)) return [];
    const names = [t.term, ...(t.also ?? [])].map((n) => n.toLowerCase()).filter((n) => n.length > 3);
    return [...new Set([...names, ...names.map((n) => `${n}s`)])].map((m) => ({ slug, m }));
  }).sort((a, b) => b.m.length - a.m.length);
