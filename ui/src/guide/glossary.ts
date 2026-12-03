/**
 * Glossary helpers for a Guide's "Words you will see" (platform/ui guide). A term is found by its slug or by one of
 * its other names (also); the filter keeps a term when every typed word starts a word in the term, its other names or
 * its definition.
 */
import { slugOf } from '../context/glossary.svelte';
import type { GuideTerm } from './types';

/** The slugs of a term's other names (each is also an anchor, so /guide#term-<alias> lands on the entry). */
export const aliasesOf = (t: GuideTerm): string[] => [...new Set((t.also ?? []).map((a) => slugOf(a)).filter((a) => a && a !== slugOf(t)))];

/** The terms the query keeps, in their given order. */
export function matchTerms(terms: GuideTerm[], q: string): GuideTerm[] {
  const tokens = q.toLowerCase().split(/\s+/).filter(Boolean);
  if (!tokens.length) return terms;
  return terms.filter((t) => {
    const words = [t.term, ...(t.also ?? []), t.def].join(' ').toLowerCase().split(/[^a-z0-9]+/).filter(Boolean);
    return tokens.every((tok) => words.some((w) => w.startsWith(tok)));
  });
}

/** The term a slug or alias names, if any. */
export const findTerm = (terms: GuideTerm[], slug: string): GuideTerm | undefined =>
  terms.find((t) => slugOf(t) === slug || aliasesOf(t).includes(slug));
