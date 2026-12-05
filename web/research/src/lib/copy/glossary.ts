/**
 * The glossary, the one source of the console's words (lib/copy, shared by the Guide and the inline term tips): every word the console shows an operator, in plain language, grouped by topic, with where it
 * appears. Definitions follow component-plain-language (plain word first, numbers say what they count, no dashes).
 * `also` lists other names the same thing goes by in the console or the logs, so a search for either finds it.
 * The deep link of a term is /guide#term-<slug>; slugOf is the one place a slug is made.
 */
import { terms as all } from './terms';

export type Place = { label: string; href: string };
export type Term = { term: string; group: string; def: string; also?: string[]; where: Place[] };
export type TermGroup = { id: string; label: string; line: string };

export const slugOf = (t: Pick<Term, 'term'> | string) =>
  (typeof t === 'string' ? t : t.term).toLowerCase().replace(/'/g, '').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');

export const termGroups: TermGroup[] = [
  { id: 'journey', label: 'The journey of a coin', line: 'The steps every new coin goes through, from listing to your decision.' },
  { id: 'research', label: 'Research and scores', line: 'What the AI researchers produce and how to read it.' },
  { id: 'safety', label: 'Safety checks', line: 'The automatic tests a new coin must pass before any AI looks at it.' },
  { id: 'decisions', label: 'Your decisions', line: 'The choices the console asks you to make, and what each one does.' },
  { id: 'market', label: 'Market words', line: 'Words from the crypto market itself, kept because there is no plainer word.' },
  { id: 'money', label: 'Money and AI costs', line: 'What the research costs, who charges for it and how it is checked.' },
  { id: 'portfolio', label: 'Watchlists and the paper portfolio', line: 'Tracking coins and practice trading with no real money.' },
  { id: 'console', label: 'The console itself', line: 'The parts of this website and the controls that run Mandate.' },
];

export const terms: Term[] = all;

/**
 * Other names a term answers to in deep links: each of its `also` names as a slug, unless that slug is another
 * term's own or another term claimed it first. So /guide#term-cooldown lands on Paused and #term-safety-screen on
 * Safety checks, and inline term tips can link with the name they know.
 */
const aliasMap = (() => {
  const own = new Set(all.map((t) => slugOf(t)));
  const m = new Map<string, Term>();
  for (const t of all) for (const a of t.also ?? []) { const s = slugOf(a); if (s && !own.has(s) && !m.has(s)) m.set(s, t); }
  return m;
})();
export const aliasesOf = (t: Term) => [...aliasMap].filter(([, x]) => x === t).map(([s]) => s);
/** The term a deep link slug names: its own slug first, then its other names. */
export const termFor = (slug: string) => all.find((t) => slugOf(t) === slug) ?? aliasMap.get(slug);

/** Every word typed must start a word in the term, its other names or its definition; term hits rank first. */
export function matchTerms(list: Term[], q: string): Term[] {
  const tokens = q.toLowerCase().split(/\s+/).filter(Boolean);
  if (!tokens.length) return list;
  const words = (s: string) => s.toLowerCase().split(/[^a-z0-9$%]+/).filter(Boolean);
  const hit = (hay: string[]) => tokens.every((t) => hay.some((w) => w.startsWith(t)));
  const scored: { t: Term; s: number }[] = [];
  for (const t of list) {
    const name = [t.term, ...(t.also ?? [])].flatMap(words);
    if (hit(name)) scored.push({ t, s: 0 });
    else if (hit([...name, ...words(t.def)])) scored.push({ t, s: 1 });
  }
  return scored.sort((a, b) => a.s - b.s).map((x) => x.t);
}

/**
 * The terms that get an inline quick tip (<Term>, <Termed>) at their first mention on a page: the words whose
 * meaning is the mandate's own. Slugs are deep link slugs (a term's own or one of its other names) and resolve with
 * termFor; a tip links to /guide#term-<the term's own slug>.
 */
export const tipSlugs = ['evidence-score', 'chance-it-is-right', 'quick-screen', 'safety-screen', 'deep-dive', 'cooldown', 'on-paper', 'banked', 'tier'];
/** The phrases <Termed> looks for in running text, longest first: each tip term's name and its other names. */
export const tipPhrases = (): { slug: string; m: string }[] => tipSlugs.flatMap((slug) => {
  const t = termFor(slug);
  if (!t) return [];
  const names = [t.term, ...(t.also ?? [])].map((n) => n.toLowerCase()).filter((n) => n.length > 3 && !['score', 'paper', 'gate', 'cheap', 'standard', 'deep', 'bundle', 'scout', 'confidence'].includes(n));
  return [...new Set([...names, ...names.map((n) => `${n}s`)])].map((m) => ({ slug, m }));
}).sort((a, b) => b.m.length - a.m.length);
/** Where a term's tip links: its section in the Guide. */
export const guideHref = (t: Term) => `/research/guide#term-${slugOf(t)}`;
