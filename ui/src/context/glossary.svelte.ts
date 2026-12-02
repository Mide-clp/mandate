/**
 * The glossary the shared Term reads (platform/ui). Each console has its own words: it calls setGlossary() once in
 * its layout with its terms. A term is found by its slug or any alias.
 */
export type GlossaryTerm = { term: string; def: string; also?: string[]; group?: string; where?: { label: string; href: string }[] };

export const slugOf = (t: Pick<GlossaryTerm, 'term'> | string) =>
  (typeof t === 'string' ? t : t.term).toLowerCase().replace(/'/g, '').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');

class Glossary {
  terms = $state.raw<GlossaryTerm[]>([]);
  private index = $derived.by(() => {
    const m = new Map<string, GlossaryTerm>();
    for (const t of this.terms) {
      m.set(slugOf(t), t);
      for (const a of t.also ?? []) m.set(slugOf(a), t);
    }
    return m;
  });
  find(slugOrWord: string): GlossaryTerm | undefined { return this.index.get(slugOf(slugOrWord)); }
}
export const glossary = new Glossary();
export const setGlossary = (terms: GlossaryTerm[]) => { glossary.terms = terms; };
export const termFor = (slug: string) => glossary.find(slug);
