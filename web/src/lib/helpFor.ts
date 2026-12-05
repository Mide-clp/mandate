// Finding a help sentence for a label, the way the prototype's m.js does: the page's own key first, then the common
// one; exact keys before keys with * (which match live figures). The sentences live in help.ts, never here.
import { voiced, HELP_REPLACED, GLOSSARY_REPLACED, GLOSSARY_ADDED, HELP_UI } from './helpVoice';
import { help, helpPages, glossary, type HelpItem } from './help';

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
const PAGE_KEY = /^(index|checkup|broken|coin|holdings|watch|mandate|vault|cases|case|proposal|record|controls|reviews|account|admin|guide|more):/;
/** A replacement from helpVoice.ts for a label: the page's own key first, then the common one; exact before *. */
function replaced(pg: string, t: string): string | undefined {
  const exact = HELP_REPLACED[`${pg}:${t}`] ?? HELP_REPLACED[t];
  if (exact !== undefined) return exact;
  const keys = Object.keys(HELP_REPLACED).filter((k) => k.includes('*'));
  for (const k of keys) if (k.startsWith(pg + ':') && wild(k.slice(pg.length + 1)).test(t)) return HELP_REPLACED[k];
  for (const k of keys) if (!PAGE_KEY.test(k) && wild(k).test(t)) return HELP_REPLACED[k];
  return undefined;
}
export function helpFor(pg: string, text: string): HelpItem | null {
  const t = text.replace(/\s+/g, ' ').trim();
  // the house voice and the plain-words deck come first (helpVoice.ts); an empty replacement means no mark
  const over = replaced(pg, t);
  if (over !== undefined) return over ? { say: over } : null;
  const e = (helpPages[pg]?.[t] ?? help[t] ?? find(helpPages[pg], t) ?? find(help, t)) || null;
  return e ? { say: voiced('', e.say), term: GUIDE_LINKED ? e.term : undefined } : null;
}
/** The prototype page a route reads its help from. */
export function helpPage(routeId: string | null): string {
  const r = routeId ?? '/';
  if (r === '/') return 'index';
  if (r === '/t/[team]') return 'mandate';
  if (r.endsWith('/proposal')) return 'proposal';
  if (r.endsWith('/cases/[id]')) return 'case';
  if (r === '/check' || r.startsWith('/checkup') || r.startsWith('/r/')) return 'checkup';
  if (r.startsWith('/coin/') && (r.includes('/broken/') || r.includes('/conditions/['))) return 'broken';
  if (r.startsWith('/coin/')) return 'coin';
  if (r === '/record') return 'calls'; // the public Record of notes; /t/[team]/record keeps 'record' (the fixes)
  if (r === '/wallet' || r.startsWith('/wallet/')) return 'holdings';
  if (r.startsWith('/watch/')) return 'watch';
  return r.split('/').pop() ?? 'index';
}
/** Whether help marks link to their term in All terms on How it works (/guide#w-{slug}). On since /guide is built. */
export const GUIDE_LINKED = true;
/** Everything setHelp and setGlossary need, from the copy file. Page entries are keyed "page:label". */
export function helpSetup() {
  const entries: Record<string, { text: string; term?: string }> = {};
  // No link to All terms while How it works is unlinked (product review 1, finding 2): an entry without a term has none.
  const term = (t: string | undefined) => (GUIDE_LINKED ? t : undefined);
  for (const [k, v] of Object.entries(help)) entries[k] = { text: voiced(k, v.say), term: term(v.term) };
  for (const [pg, m] of Object.entries(helpPages)) for (const [k, v] of Object.entries(m)) entries[`${pg}:${k}`] = { text: voiced(`${pg}:${k}`, v.say), term: term(v.term) };
  // entries the copy file does not have yet, from the review (see helpVoice.ts)
  for (const [k, t] of Object.entries(HELP_REPLACED)) if (!(k in entries) && t) entries[k] = { text: t };
  for (const k of Object.keys(entries)) if (!entries[k].text) delete entries[k];
  return {
    entries,
    options: {
      markLabel: (label: string) => `${HELP_UI.about} ${label}`,
      moreLabel: (term: string) => `${HELP_UI.glossary} ${term}`, // the house voice names the list "All terms"
      termHref: (slug: string) => `/guide#w-${slug}`
    },
    glossary: [
      ...glossary.flatMap((g) => {
        const r = GLOSSARY_REPLACED[g.term];
        return r === null ? [] : [r ?? { term: g.term, def: g.def }];
      }),
      ...GLOSSARY_ADDED.filter((a) => !glossary.some((g) => g.term === a.term))
    ]
  };
}
