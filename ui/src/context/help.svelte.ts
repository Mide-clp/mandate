/**
 * The help copy InfoTip reads (platform/ui). Each app calls setHelp() once in its layout with entries from its own
 * copy file: a key (say "holdings.value") gives one plain sentence (what this means for you) and, optionally, the
 * glossary slug it links to. The component never makes up words: a key with no entry shows no help mark.
 * The few words around the sentence (the mark's accessible name and the glossary link) are options with plain
 * defaults, so an app's copy file can own those too.
 */
import { glossary, slugOf } from './glossary.svelte';

export type HelpEntry = { text: string; term?: string };
export type HelpOptions = {
  /** Accessible name of the help mark, given what it explains (default "About Amount"). */
  markLabel?: (label: string) => string;
  /** Words of the glossary link, given the glossary term (default "Amount in the glossary"). */
  moreLabel?: (term: string) => string;
  /** Where a glossary slug lives (default "/guide#term-<slug>", the Guide's deep link). */
  termHref?: (slug: string) => string;
};

class Help {
  entries = $state.raw<Record<string, HelpEntry>>({});
  options = $state.raw<Required<HelpOptions>>(defaults());
  find(key: string): HelpEntry | undefined { return this.entries[key]; }
  /** The glossary link for an entry's term: its words and href, or undefined when there is no term. */
  link(term: string | undefined): { href: string; label: string } | undefined {
    if (!term) return undefined;
    const slug = slugOf(term);
    const word = glossary.find(slug)?.term ?? term;
    return { href: this.options.termHref(slug), label: this.options.moreLabel(word) };
  }
}

function defaults(): Required<HelpOptions> {
  return {
    markLabel: (label) => `About ${label}`,
    moreLabel: (term) => `${term} in the glossary`,
    termHref: (slug) => `/guide#term-${slug}`,
  };
}

export const help = new Help();
export const setHelp = (entries: Record<string, HelpEntry>, options: HelpOptions = {}) => {
  help.entries = entries;
  help.options = { ...defaults(), ...options };
};
