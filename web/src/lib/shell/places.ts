import type { GlyphName } from '$lib/ui/glyphs';

// The five places of the public shell (PLAN-v3 1b; HANDOFF 4 Dec "Navigation" and 5 Dec "Navigation and shell"):
// the same words everywhere. Links in the top bar on desk, the current one underlined in green; a five-item tab bar
// on the phone (prototype m.js PNAV and PCUR).
export type Place = { id: 'home' | 'holdings' | 'record' | 'activity' | 'guide'; label: string; href: string; icon: GlyphName };
export const PLACES: Place[] = [
  { id: 'home', label: 'Home', href: '/', icon: 'sheet' },
  { id: 'holdings', label: 'Holdings', href: '/holdings', icon: 'wallet' },
  { id: 'record', label: 'Record', href: '/record', icon: 'record' },
  { id: 'activity', label: 'Activity', href: '/activity', icon: 'roll' },
  { id: 'guide', label: 'How it works', href: '/guide', icon: 'book' }
];

/** Which place a page belongs to. A wallet, a check-up, Check this every hour and a broken condition belong to
 *  Holdings; a coin page belongs to none. */
export function placeOf(pathname: string): Place['id'] | null {
  const p = pathname.replace(/\/+$/, '') || '/';
  if (p === '/') return 'home';
  if (/^\/(holdings|wallet|checkup|watch|r)(\/|$)/.test(p) || /^\/coin\/[^/]+\/broken(\/|$)/.test(p)) return 'holdings';
  if (/^\/record(\/|$)/.test(p)) return 'record';
  if (/^\/activity(\/|$)/.test(p)) return 'activity';
  if (/^\/guide(\/|$)/.test(p)) return 'guide';
  return null;
}
