import type { GlyphName } from '$lib/ui/glyphs';

// The places of the public shell, the same words everywhere. On desk they are links in the top bar, the current one
// underlined in green: group 1 (Coins, Record) leads and group 2 (Wallets, Squads, Activity, How it works) sits after a
// thin divider. On the phone a five-item tab bar takes Coins, Record, Wallets, Squads and More.
export type PlaceId = 'coins' | 'record' | 'wallets' | 'squads' | 'activity' | 'guide' | 'more';
export type Place = { id: PlaceId; label: string; href: string; icon: GlyphName; group: 1 | 2 };
export const PLACES: Place[] = [
  { id: 'coins', label: 'Coins', href: '/', icon: 'look', group: 1 },
  { id: 'record', label: 'Record', href: '/record', icon: 'record', group: 1 },
  { id: 'wallets', label: 'Wallets', href: '/wallet', icon: 'wallet', group: 2 },
  { id: 'squads', label: 'Squads', href: '/check', icon: 'vault', group: 2 },
  { id: 'activity', label: 'Activity', href: '/activity', icon: 'roll', group: 2 },
  { id: 'guide', label: 'How it works', href: '/guide', icon: 'book', group: 2 }
];
export const MORE_PLACE: Place = { id: 'more', label: 'More', href: '/more', icon: 'more', group: 2 };
/** The phone tab bar: the first four places, then More. */
export const TABS: Place[] = [...PLACES.slice(0, 4), MORE_PLACE];
/** The places the phone's More holds; on them, More is the current tab. */
export const UNDER_MORE: PlaceId[] = ['activity', 'guide', 'more'];

/** Which place a page belongs to. A coin and its conditions belong to Coins; a wallet to Wallets; a check-up, a shared
 *  check-up and Check this every hour to Squads. */
export function placeOf(pathname: string): PlaceId | null {
  const p = pathname.replace(/\/+$/, '') || '/';
  if (p === '/' || /^\/coin(\/|$)/.test(p)) return 'coins';
  if (/^\/(wallet|holdings)(\/|$)/.test(p)) return 'wallets';
  if (/^\/(check|checkup|watch|r)(\/|$)/.test(p)) return 'squads';
  if (/^\/record(\/|$)/.test(p)) return 'record';
  if (/^\/activity(\/|$)/.test(p)) return 'activity';
  if (/^\/guide(\/|$)/.test(p)) return 'guide';
  if (/^\/more(\/|$)/.test(p)) return 'more';
  return null;
}
