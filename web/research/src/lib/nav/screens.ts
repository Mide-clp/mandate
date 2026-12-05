/**
 * The screen registry (stack skill step 1). The sidebar tree, the phone tab bar and its More sheet, the section tab
 * strips, the breadcrumbs, the command bar, the G chords and the document title all read this one list; a screen is
 * not done until it has a row here.
 * `value` is the command bar value (go:<id>); `chord` is one uppercase letter or null (rendered "G then H");
 * `nav: true` marks a top-level sidebar section; `parent` nests a screen under one (two levels at most);
 * `order` sorts siblings; `phone: true` gives a top-level section its own phone tab (the rest live under More);
 * `title` feeds document.title.
 * Reserved letters: chords H, L, R, W, M, P, T, G; list keys J, K, U, H, X, F, A, C, [, ], 1, 2, 3, ?, /; mod+K, mod+B.
 */
import type { GlyphName } from '#lib/components/Glyph.svelte';

export type ScreenParams = Record<string, string>;
export type Screen = {
  id: string;
  label: string;
  /** The shorter name a child carries inside its section (the sidebar tree, the section tabs); defaults to label. */
  navLabel?: string;
  /** Command bar Go to value (go:<id>) for screens without a [param]; null for detail screens (reached by search hits). */
  value: string | null;
  path: string;
  /** A top-level sidebar section. */
  nav: boolean;
  /** The screen this one sits under: a section for its lists, a list for its detail screens. */
  parent?: string;
  /** Sort key among siblings (sidebar, tab strip, More sheet); rows without one keep their array order. */
  order?: number;
  chord: string | null;
  /** A top-level section with its own phone tab; every other section is one tap away under More. */
  phone: boolean;
  title: (p: ScreenParams) => string;
  glyph?: GlyphName;
  keywords?: string[];
  /** A neutral platform page (D37): drawn by the platform layout, reached from the switcher and the command bar. */
  platform?: boolean;
  /** Freshness tier in ms: past it the stale banner replaces the as-of line (memo: Activity 1 min, others 5 min). */
  tier: number;
};

const MIN = 60_000;
export const screens: Screen[] = [
  { id: 'home', label: 'Home', value: 'go:home', path: '/research/admin', nav: true, order: 1, chord: 'H', phone: true, title: () => 'Home', glyph: 'house', tier: 5 * MIN, keywords: ['needs you', 'inbox', 'digest', 'since you looked', 'desk'] },

  { id: 'live', label: 'Activity', navLabel: 'Live', value: 'go:live', path: '/research/admin/live', nav: true, order: 2, chord: 'L', phone: true, title: () => 'Activity', glyph: 'activity', tier: MIN, keywords: ['live', 'jobs', 'providers', 'running', 'errors', 'presence'] },
  // The lead (22 Oct 2026; operator: "it should have its own page ... so I can approve the flow or review it"): the
  // chains of actions it proposes, each waiting for you, its track record and its switch.
  { id: 'lead', label: 'Lead', value: 'go:lead', path: '/research/admin/lead', nav: false, parent: 'live', order: 1.7, chord: null, phone: false, title: () => 'Lead', tier: MIN, keywords: ['lead agent', 'proposals', 'chains', 'accept or deny', 'track record'] },
  { id: 'queue', label: 'Queue', value: 'go:queue', path: '/research/admin/queue', nav: false, parent: 'live', order: 2, chord: null, phone: false, title: () => 'Queue', tier: MIN, keywords: ['job queue', 'in line', 'pending', 'waiting', 'next up', 'running now', 'move to front', 'cancel a job'] },
  { id: 'tape', label: 'Activity log', value: 'go:tape', path: '/research/admin/tape', nav: false, parent: 'live', order: 3, chord: null, phone: false, title: () => 'Activity log', tier: MIN, keywords: ['events', 'log', 'history', 'what happened'] },
  { id: 'ops', label: 'System status', value: 'go:ops', path: '/research/admin/ops', nav: false, parent: 'live', order: 4, chord: null, phone: false, title: () => 'System status', tier: MIN, keywords: ['errors', 'jobs', 'AI services', 'diagnostics', 'health'] },

  // Research is the flow, one page per stage (12 Oct 2026; the operator: "each 'safety check, screened, picked for a
  // deep dive' each have their own page, with ability to turn them on and off"). The landing is the flow overview.
  { id: 'research', label: 'Research', navLabel: 'Overview', value: 'go:research', path: '/research/admin/flow', nav: true, order: 3, chord: 'R', phone: false, title: () => 'Research', glyph: 'book-open', tier: 5 * MIN, keywords: ['pipeline', 'flow', 'stages', 'what needs me', 'overview'] },
  { id: 'stage-research', label: 'Deep research', value: 'go:stage-research', path: '/research/admin/stages/research', nav: false, parent: 'research', order: 1.5, chord: null, phone: false, title: () => 'Deep research', tier: 5 * MIN, keywords: ['deep dive', 'running', 'queued', 'failed', 'interrupted', 'cost per dive'] },
  { id: 'stage-verdict', label: 'Verdict', value: 'go:stage-verdict', path: '/research/admin/stages/verdict', nav: false, parent: 'research', order: 1.6, chord: null, phone: false, title: () => 'Verdict', tier: 5 * MIN, keywords: ['watch', 'reject', 'finished research', 'evidence score', 'decide'] },
  { id: 'stage-portfolio', label: 'Portfolio jobs', value: 'go:stage-portfolio', path: '/research/admin/stages/portfolio', nav: false, parent: 'research', order: 1.7, chord: null, phone: false, title: () => 'Portfolio jobs', tier: 5 * MIN, keywords: ['fact pack', 'data snapshot', 'thesis check', 'book review', 'thesis building'] },
  // Themes (docs/plan/themes.md, 12 Oct 2026): beside the flow, like Portfolio jobs. The operator: "zec flew due to
  // privacy and I believe near is as well, the mandate should be able to discover things like this".

  // Library: the full lists and the records behind every stage (claims, AI sessions), out of the flow's way.
  { id: 'researched', label: 'Library', navLabel: 'Researched', value: 'go:researched', path: '/research/admin/researched', nav: true, order: 3.5, chord: null, phone: false, title: () => 'Researched', glyph: 'archive', tier: 5 * MIN, keywords: ['researched', 'reports', 'evidence score', 'chance', 'records', 'library', 'the desk'] },
  { id: 'subjects', label: 'All assets', value: 'go:subjects', path: '/research/admin/assets', nav: false, parent: 'researched', order: 3, chord: null, phone: false, title: () => 'All assets', tier: 5 * MIN, keywords: ['subjects', 'coins', 'tokens'] },
  { id: 'bundles', label: 'Deep dives', value: 'go:bundles', path: '/research/admin/deep-dives', nav: false, parent: 'researched', order: 4, chord: null, phone: false, title: () => 'Deep dives', tier: 5 * MIN, keywords: ['bundles', 'research runs'] },
  { id: 'runs', label: 'AI sessions', value: 'go:runs', path: '/research/admin/runs', nav: false, parent: 'researched', order: 5, chord: null, phone: false, title: () => 'AI sessions', tier: 5 * MIN, keywords: ['runs', 'models', 'turns'] },
  { id: 'evidence', label: 'Evidence', value: 'go:evidence', path: '/research/admin/evidence', nav: false, parent: 'researched', order: 6, chord: null, phone: false, title: () => 'Evidence', tier: 5 * MIN, keywords: ['claims', 'sources', 'for and against'] },
  // Detail screens: no chord and no Go to value because they need an id; the command bar reaches them by search hits.
  { id: 'subject', label: 'Asset', value: null, path: '/research/coin/[id]', nav: false, parent: 'subjects', chord: null, phone: false, title: (p) => p.subject ?? 'Asset', tier: 5 * MIN },
  { id: 'bundle', label: 'Deep dive', value: null, path: '/research/deep-dive/[id]', nav: false, parent: 'bundles', chord: null, phone: false, title: (p) => `Deep dive ${(p.id ?? '').slice(0, 8)}`, tier: 5 * MIN },
  { id: 'run', label: 'AI session', value: null, path: '/research/admin/runs/[id]', nav: false, parent: 'runs', chord: null, phone: false, title: (p) => `AI session ${(p.id ?? '').slice(0, 8)}`, tier: 5 * MIN },

  { id: 'watchlist', label: 'Watchlists', value: 'go:watchlist', path: '/research/admin/watchlist', nav: true, order: 4, chord: 'W', phone: false, title: () => 'Watchlists', glyph: 'eye', tier: 5 * MIN, keywords: ['watching', 'lists', 'tracked coins', 'entry price', 'move since added'] },
  { id: 'portfolio', label: 'Portfolio', value: 'go:portfolio', path: '/research/admin/portfolio', nav: true, order: 5, chord: 'P', phone: false, title: () => 'Portfolio', glyph: 'arrow-up-right', tier: 5 * MIN, keywords: ['book', 'paper book', 'positions', 'holdings', 'thesis', 'exit plan', 'exit ladder', 'banked', 'on paper', 'research this', 'build thesis'] },
  // The daily portfolio review (14 Oct 2026): each position's note, the deep dives it asked for and the ideas it added.
  { id: 'portfolio-review', label: 'Daily portfolio review', navLabel: 'Daily review', value: 'go:portfolio-review', path: '/research/admin/portfolio/review', nav: false, parent: 'portfolio', order: 1, chord: null, phone: false, title: () => 'Daily portfolio review', tier: 5 * MIN, keywords: ['daily review', 'position notes', 'portfolio ideas', 'similar assets', 'recommendations', 'escalation', 'deep dive'] },
  { id: 'money', label: 'Money', value: 'go:money', path: '/research/admin/money', nav: true, order: 6, chord: 'M', phone: true, title: () => 'Money', glyph: 'coins', tier: 5 * MIN, keywords: ['costs', 'spend', 'budget', 'bill', 'AI credit', 'top up', 'ledger'] },
  { id: 'controls', label: 'Controls', value: 'go:controls', path: '/research/admin/controls', nav: false, parent: 'live', order: 5, chord: null, phone: false, title: () => 'Controls', tier: 5 * MIN, keywords: ['pause', 'resume', 'pause everything', 'stop', 'find new', 'safety check', 'scouting', 'deep research', 'verdict', 'portfolio jobs'] },

  // The platform's own pages (decision D37, docs/plan/platform-shell.md): one Notification Center and one Settings for
  // every app, under /platform with the platform layout. They are not research sections (no sidebar row, no tab); the
  // switcher, the bell and the command bar reach them, and G then T still opens Settings.
  { id: 'tune', label: 'Settings', value: 'go:tune', path: '/research/platform/settings', nav: false, platform: true, chord: 'T', phone: false, title: () => 'Settings', glyph: 'sliders-horizontal', tier: 5 * MIN, keywords: ['tune', 'policy', 'which AI', 'prompts', 'budgets', 'kill switch', 'theme', 'shortcuts', 'platform', 'meme desk settings'] },
  // In-app notifications (15 Oct 2026; operator: "could we add in App notification section"), one Notification Center
  // for every app since D37: grouped by app, with a filter per app.
  { id: 'notifications', label: 'Notifications', value: 'go:notifications', path: '/research/platform/notifications', nav: false, platform: true, chord: null, phone: false, title: () => 'Notifications', tier: MIN, keywords: ['alerts', 'bell', 'inbox', 'needs you', 'worth knowing', 'fyi', 'failed jobs', 'mark read', 'unread', 'meme desk', 'platform'] },
  { id: 'platform-spend', label: 'Spend by app', value: 'go:platform-spend', path: '/research/platform/spend', nav: false, platform: true, chord: null, phone: false, title: () => 'Spend by app', tier: 5 * MIN, keywords: ['spend', 'daily cap', 'meme desk spend', 'every app', 'platform'] },
  { id: 'platform', label: 'Platform overview', value: 'go:platform', path: '/research/platform', nav: false, platform: true, chord: null, phone: false, title: () => 'Platform', tier: 5 * MIN, keywords: ['platform', 'apps', 'switch app', 'meme desk', 'every app'] },
];

/** Registry screens whose route is built on Screen (it brings its own main landmark and regions). */
export const onScreen = new Set(screens.map((s) => s.id));

const byOrder = (a: Screen, b: Screen) => (a.order ?? 99) - (b.order ?? 99);
export const screenById = (id: string | undefined) => (id ? screens.find((s) => s.id === id) : undefined);
/** The top-level sidebar sections, in order. */
export const navScreens = () => screens.filter((s) => s.nav).sort(byOrder);
/** Every screen with a G chord: the research sections' and the platform pages' (G then T opens Settings). */
export const chordScreens = () => screens.filter((s) => s.chord);
/** A section's pages: the section itself first, then its children without a [param], in order. */
export const sectionPages = (sectionId: string): Screen[] => {
  const top = screenById(sectionId);
  if (!top) return [];
  return [top, ...screens.filter((s) => s.parent === sectionId && !s.path.includes('[')).sort(byOrder)];
};
/** The sidebar tree: each section with its child pages (empty for a section with one page). */
export const navTree = () => navScreens().map((s) => ({ screen: s, children: sectionPages(s.id).slice(1) }));
/** Phone tab bar: the sections marked phone, in sidebar order; More holds the rest. */
export const tabScreens = () => navScreens().filter((s) => s.phone);

const matches = (pattern: string, pathname: string): ScreenParams | null => {
  const a = pattern.split('/'), b = pathname.replace(/\/$/, '').split('/');
  
  if (a.length !== b.length) return null;
  const params: ScreenParams = {};
  for (let i = 0; i < a.length; i++) {
    const m = a[i].match(/^\[(\w+)\]$/);
    if (m) params[m[1]] = decodeURIComponent(b[i]);
    else if (a[i] !== b[i]) return null;
  }
  return params;
};

/** The registry row and params for a pathname, or undefined for an unknown route. */
export function screenFor(pathname: string): { screen: Screen; params: ScreenParams } | undefined {
  for (const s of screens) { const p = matches(s.path, pathname); if (p) return { screen: s, params: p }; }
  return undefined;
}

/** A screen and its ancestors, top-level section first. */
export function lineage(id: string): Screen[] {
  const out: Screen[] = [];
  for (let s = screenById(id); s && out.length < 4; s = screenById(s.parent)) out.unshift(s);
  return out;
}

/** The sidebar section that is current for a pathname: the top of the screen's lineage. */
export function sectionFor(pathname: string): string | undefined {
  const hit = screenFor(pathname);
  return hit ? lineage(hit.screen.id)[0]?.id : undefined;
}

/** Title for the top bar and document.title on any route. */
export function titleFor(pathname: string): string {
  const hit = screenFor(pathname);
  return hit ? hit.screen.title(hit.params) : 'Mandate';
}

export const tierFor = (pathname: string): number => {
  const hit = screenFor(pathname);
  return hit?.screen.tier ?? 5 * MIN;
};

/** A breadcrumb: a link for every ancestor, plain text for the page itself. */
export type Crumb = { label: string; href?: string };
/** The trail for a screen from its registry parents, ending in `here` (the entity's name): Research > Deep dives > X. */
export const crumbsFor = (id: string, here: string): Crumb[] => {
  const line = lineage(id);
  return [...line.slice(0, -1).map((s, i) => ({ label: i === 0 ? s.label : (s.navLabel ?? s.label), href: s.path })), { label: here }];
};
