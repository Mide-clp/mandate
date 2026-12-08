/**
 * The help copy that InfoTip reads. Each app calls setHelp() one time in its layout, with entries from its copy file.
 * A key (for example "holdings.value") gives one plain sentence (what this means for you).
 * Optionally, it also gives the glossary slug that it links to.
 * The component never makes up words. A key with no entry shows no help mark.
 * The few words around the sentence (the accessible name of the mark and the glossary link) are options with plain
 * defaults. Thus the copy file of an app can also own them.
 */
import { glossary, slugOf } from './glossary.svelte';

export type HelpEntry = { text: string; term?: string };
export type HelpOptions = {
  /** The accessible name of the help mark, given the item that it explains (default "About Amount"). */
  markLabel?: (label: string) => string;
  /** The words of the glossary link, given the glossary term (default "Amount in All terms", the shared name of the glossary). */
  moreLabel?: (term: string) => string;
  /** The location of a glossary slug (default "/guide#term-<slug>", the deep link of the Guide). */
  termHref?: (slug: string) => string;
  /** Opens the glossary in place and does not follow the link. The link still has termHref. */
  onTerm?: (slug: string) => void;
  /** Closes an open bubble on any scroll, and does not move it with its mark (default false). */
  closeOnScroll?: boolean;
};
type Options = Required<Omit<HelpOptions, 'onTerm'>> & Pick<HelpOptions, 'onTerm'>;

class Help {
  entries = $state.raw<Record<string, HelpEntry>>({});
  options = $state.raw<Options>(defaults());
  find(key: string): HelpEntry | undefined { return this.entries[key]; }
  /** The glossary link for the term of an entry: its words and href, or undefined when there is no term. */
  link(term: string | undefined): { href: string; label: string; slug: string } | undefined {
    if (!term) return undefined;
    const slug = slugOf(term);
    const word = glossary.find(slug)?.term ?? term;
    return { href: this.options.termHref(slug), label: this.options.moreLabel(word), slug };
  }
}

function defaults(): Options {
  return {
    markLabel: (label) => `About ${label}`,
    moreLabel: (term) => `${term} in All terms`,
    termHref: (slug) => `/guide#term-${slug}`,
    closeOnScroll: false,
  };
}

export const help = new Help();
export const setHelp = (entries: Record<string, HelpEntry>, options: HelpOptions = {}) => {
  help.entries = entries;
  help.options = { ...defaults(), ...options };
};
