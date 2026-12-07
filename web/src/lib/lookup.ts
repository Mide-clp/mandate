// The coin lookup (Home's field and the top bar's): matching coins from GET /api/search (the coins Mandate follows and
// the notes it has written, each marked with whether Mandate has a note on it). A ticker that matches none still opens
// its coin page, where the core looks it up; a pasted address is asked of GET /api/resolve.
import { looksLikeAddress, resolve, ticker, lookups, type Resolved } from '$lib/checkup';
import { dayUsed } from '$lib/api';
import { searchCoins, type SearchMatch } from '$lib/desk';

export type Match = SearchMatch;

/** Coins matching what was typed, best first; none when the search cannot be read. */
export const findCoins = (q: string): Promise<Match[]> => (q.trim() ? searchCoins(q.trim()).then((r) => ((lookups.spent = false), r), (e) => ((lookups.spent = dayUsed(e)), [])) : Promise.resolve([]));
/** True when the last search or address lookup was refused because the day's reads are used. */
export const searchSpent = () => lookups.spent;

export const coinHref = (id: string) => `/coin/${encodeURIComponent(id)}`;
/** A coin the person entered or opened from a wallet. The coin page decides what w=1 starts; signed out it starts nothing. */
export const enteredHref = (id: string) => `${coinHref(id)}?w=1`;

/** What a pasted address is, asked once and kept for the page. */
const asked = new Map<string, Promise<Resolved | null>>();
export function whatIs(v: string): Promise<Resolved | null> {
  if (!asked.has(v)) asked.set(v, resolve(v).then((r) => (r === null && asked.delete(v), r)));
  return asked.get(v)!;
}

/** Where a lookup goes: a known coin, a coin address, a wallet, a Squads, or a ticker's coin page. */
export async function lookupHref(v: string): Promise<string | null> {
  const t = v.trim();
  if (!t) return null;
  if (looksLikeAddress(t)) {
    const r = await whatIs(t);
    if (r?.kind === 'wallet') return `/wallet/${encodeURIComponent(t)}`;
    if (r?.kind === 'squads' || r?.kind === 'vault') return `/check/${encodeURIComponent(t)}`;
    return enteredHref(t);
  }
  const m = (await findCoins(t))[0];
  if (m) return enteredHref(m.id);
  if (/^\$?[A-Za-z][A-Za-z0-9]{1,9}$/.test(t)) return enteredHref(ticker(t));
  return null;
}
