// Finding a help sentence for a label, the way the prototype's m.js does: the page's own key first, then the common
// one; exact keys before keys with * (which match live figures). The sentences live in help.ts, never here.
import { help, helpPages, glossary, helpUi, type HelpItem } from './help';

const rx = new Map<string, RegExp>();
function wild(key: string) {
  let r = rx.get(key);
  if (!r) rx.set(key, (r = new RegExp('^' + key.split('*').map((s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('.*') + '$')));
  return r;
}
function find(map: Record<string, HelpItem> | undefined, text: string): HelpItem | null {
  if (!map) return null;
  if (map[text]) return map[text];
  for (const k in map) if (k.includes('*') && wild(k).test(text)) return map[k];
  return null;
}
export function helpFor(pg: string, text: string): HelpItem | null {
  const t = text.replace(/\s+/g, ' ').trim();
  return (helpPages[pg]?.[t] ?? help[t] ?? find(helpPages[pg], t) ?? find(help, t)) || null;
}
/** The prototype page a route reads its help from. */
export function helpPage(routeId: string | null): string {
  const r = routeId ?? '/';
  if (r === '/') return 'index';
  if (r === '/t/[team]') return 'mandate';
  if (r.endsWith('/proposal')) return 'proposal';
  if (r.endsWith('/cases/[id]')) return 'case';
  return r.split('/').pop() ?? 'index';
}
/** Everything setHelp and setGlossary need, from the copy file. Page entries are keyed "page:label". */
export function helpSetup() {
  const entries: Record<string, { text: string; term?: string }> = {};
  for (const [k, v] of Object.entries(help)) entries[k] = { text: v.say, term: v.term };
  for (const [pg, m] of Object.entries(helpPages)) for (const [k, v] of Object.entries(m)) entries[`${pg}:${k}`] = { text: v.say, term: v.term };
  return {
    entries,
    options: {
      markLabel: (label: string) => `${helpUi.about} ${label}`,
      moreLabel: (term: string) => `${helpUi.glossary} ${term}`,
      termHref: (slug: string) => `/guide#w-${slug}`
    },
    glossary: glossary.map((g) => ({ term: g.term, def: g.def }))
  };
}
