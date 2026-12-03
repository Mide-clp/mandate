import type { GlyphName } from '$lib/ui/glyphs';

// The team's navigation: five primary places, then More. Routes are relative to /t/{team}.
export type NavItem = { id: string; label: string; path: string; icon: GlyphName };
export const NAV: NavItem[] = [
  { id: 'home', label: 'Home', path: '', icon: 'sheet' },
  { id: 'vault', label: 'Treasury', path: '/vault', icon: 'vault' },
  { id: 'cases', label: 'Problems', path: '/cases', icon: 'cases' },
  { id: 'record', label: 'Track record', path: '/record', icon: 'record' },
  { id: 'controls', label: 'Controls', path: '/controls', icon: 'controls' }
];
export const MORE: NavItem[] = [
  { id: 'reviews', label: "The agent's rounds", path: '/reviews', icon: 'roll' },
  { id: 'guide', label: 'How it works', path: '/guide', icon: 'book' },
  { id: 'account', label: 'Account', path: '/account', icon: 'person' }
];

/** Which item a pathname belongs to: /t/1/cases/3/proposal is under Problems. */
export function current(pathname: string): string {
  const m = pathname.match(/^\/t\/\d+(\/[^/]+)?/);
  if (!m) return pathname.startsWith('/guide') ? 'guide' : pathname.startsWith('/account') ? 'account' : '';
  const seg = m[1] ?? '';
  if (!seg) return 'home';
  return seg.slice(1);
}
