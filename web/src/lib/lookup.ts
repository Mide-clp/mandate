// The coin lookup, in Home's field and the top bar. GET /api/search gives the coins that match.
// Each result says if Mandate has a note on the coin.
// A ticker with no match still opens its coin page, and the core looks it up there.
// GET /api/resolve identifies a pasted address.
import { looksLikeAddress, resolve, ticker, lookups, type Resolved } from '$lib/checkup';
import { dayUsed } from '$lib/api';
import { searchCoins, type SearchMatch } from '$lib/desk';

export type Match = SearchMatch;

/** Coins that match the text, best first. None when the search fails. */
export const findCoins = (q: string): Promise<Match[]> => (q.trim() ? searchCoins(q.trim()).then((r) => ((lookups.spent = false), r), (e) => ((lookups.spent = dayUsed(e)), [])) : Promise.resolve([]));
/** True when the core refused the last search or lookup because the visitor used all reads for the day. */
export const searchSpent = () => lookups.spent;

export const coinHref = (id: string) => `/coin/${encodeURIComponent(id)}`;
/** A coin that the person entered or opened from a wallet. The coin page decides what w=1 starts. Signed out, it starts nothing. */
export const enteredHref = (id: string) => `${coinHref(id)}?w=1`;

/** What a pasted address is. The page asks one time and keeps the answer. */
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
