/**
 * Retired routes and where they went (stack skill step 7: this skill owns the map). A legacy directory is deleted in
 * the same change that adds its path here. /styleguide is retired in favour of Storybook.
 */
export const legacy: Record<string, string> = {
  '/styleguide': '/research',
  // Stage pages (12 Oct 2026): the flow lives at /research and /stages/<key>; the words people type also land there.
  '/research/admin/stages': '/research/admin/flow', '/research/admin/stages/signoff': '/research/signoff', '/research/admin/stages/safety': '/research/admin/stages/screen', '/research/admin/stages/scouting': '/research/admin/stages/scout',
  '/research/admin/stages/deep-research': '/research/admin/stages/research', '/research/admin/flow/desk': '/research/admin/researched',
  // Domain words (18 Oct 2026, the asset page redesign): an asset, a deep dive, an idea, settings.
  '/subjects': '/research/admin/assets', '/bundles': '/research/admin/deep-dives', '/candidates': '/research/ideas', // words-ok: the retired URLs this map redirects
  // The platform shell (8 Nov 2026, docs/plan/platform-shell.md): Settings and the Notification Center are the
  // platform's pages, not the research app's; stored links and checks keep the old paths.
  '/tune': '/research/platform/settings', '/settings': '/research/platform/settings', '/notifications': '/research/platform/notifications', // words-ok
  '/keys': '/research/platform/settings#platform',
};

/** Retired path prefixes with an id after them: /subjects/{id} is /assets/{id}. */
export const legacyPrefix: [string, string][] = [['/subjects/', '/research/coin/'], ['/bundles/', '/research/deep-dive/']]; // words-ok

/**
 * Where a retired URL goes now, keeping its query and its hash: stored notification links end in #thesis, and the
 * old pages took ?pick=. Returns null for a current URL. The load reads the hash from the browser, which SvelteKit's
 * load URL leaves out; the console has no server rendering, so it always runs there.
 */
export function legacyTarget(pathname: string, search: string, hash: string): string | null {
  const path = pathname.length > 1 ? pathname.replace(/\/$/, '') : pathname;
  // Spend for another app, or every app, is the platform's (/money?app=meme, /money?app=all); /money alone stays the
  // research app's own Money screen.
  if (path === '/research/admin/money') {
    const app = new URLSearchParams(search).get('app');
    return app === 'meme' || app === 'all' ? `/research/platform/spend${search}${hash}` : null;
  }
  let to = legacy[path];
  // A target with its own anchor (/keys) keeps it unless the old link carried one.
  if (to?.includes('#')) return hash ? to.split('#')[0] + search + hash : to.replace('#', `${search}#`);
  if (!to) for (const [from, now] of legacyPrefix) if (path.startsWith(from) && path.length > from.length) { to = now + path.slice(from.length); break; }
  return to ? to + search + hash : null;
}

