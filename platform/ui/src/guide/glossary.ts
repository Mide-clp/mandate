/**
 * Glossary helpers for "Words you will see" on a Guide.
 * A term is found by its slug or by one of its other names (also).
 * The filter keeps a term when each typed word starts a word in the term, in its other names or in its definition.
 */
import { slugOf } from '../context/glossary.svelte';
import type { GuideTerm } from './types';

/** The slugs of the other names of a term. Each is also an anchor, so /guide#term-<alias> goes to the entry. */
export const aliasesOf = (t: GuideTerm): string[] => [...new Set((t.also ?? []).map((a) => slugOf(a)).filter((a) => a && a !== slugOf(t)))];

/** The terms that the query keeps, in their given order. */
export function matchTerms(terms: GuideTerm[], q: string): GuideTerm[] {
  const tokens = q.toLowerCase().split(/\s+/).filter(Boolean);
  if (!tokens.length) return terms;
  return terms.filter((t) => {
    const words = [t.term, ...(t.also ?? []), t.def].join(' ').toLowerCase().split(/[^a-z0-9]+/).filter(Boolean);
    return tokens.every((tok) => words.some((w) => w.startsWith(tok)));
  });
}

/** The term that a slug or alias names, if there is one. */
export const findTerm = (terms: GuideTerm[], slug: string): GuideTerm | undefined =>
  terms.find((t) => slugOf(t) === slug || aliasesOf(t).includes(slug));
