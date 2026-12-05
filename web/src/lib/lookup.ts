// The coin lookup (Home's field and the top bar's): matching coins from the coins Mandate follows (GET /api/watchset)
// and the notes it has written (GET /api/record), each marked with whether Mandate has a call on it. A ticker that
// matches none still opens its coin page, where the core looks it up on CoinGecko; a pasted address is asked of
// GET /api/resolve.
import { getRecord, getWatchset, type RecordOut } from '$lib/record';
import { looksLikeAddress, resolve, ticker, type Resolved } from '$lib/checkup';

export type Match = { id: string; symbol: string; name: string; mint: string; call: boolean };
type Index = { coins: Match[]; rec: RecordOut | null };

let index: Promise<Index> | null = null;

/** The coins to match against, read once per page load. */
export function coinIndex(): Promise<Index> {
  if (!index) {
    index = Promise.allSettled([getWatchset(), getRecord()]).then(([w, r]) => {
      const rec = r.status === 'fulfilled' ? r.value : null;
      const called = new Set((rec?.notes ?? []).map((n) => n.coin.mint));
      const by = new Map<string, Match>();
      for (const n of rec?.notes ?? []) {
        if (!n.coin.mint || by.has(n.coin.mint)) continue;
        by.set(n.coin.mint, { id: n.coin.mint, symbol: (n.coin.symbol || '').toUpperCase(), name: n.coin.name || '', mint: n.coin.mint, call: true });
      }
      for (const c of w.status === 'fulfilled' ? w.value.coins : []) {
        if (!c.mint || by.has(c.mint)) continue;
        by.set(c.mint, { id: c.mint, symbol: (c.symbol || '').toUpperCase(), name: c.name || '', mint: c.mint, call: called.has(c.mint) });
      }
      return { coins: [...by.values()], rec };
    });
    // a failed read is tried again on the next lookup
    index.then((x) => { if (!x.coins.length) index = null; });
  }
  return index;
}

/** Coins whose ticker, name or address starts with (or, for names, contains) what was typed; best first. */
export function matchCoins(coins: Match[], q: string, max = 6): Match[] {
  const v = q.trim().replace(/^\$/, '').toLowerCase();
  if (!v) return [];
  const score = (c: Match) => {
    const s = c.symbol.toLowerCase(), n = c.name.toLowerCase();
    if (s === v) return 0;
    if (c.mint === q.trim()) return 0;
    if (s.startsWith(v)) return 1;
    if (n.startsWith(v)) return 2;
    if (n.includes(v)) return 3;
    if (v.length >= 4 && c.mint.toLowerCase().startsWith(v)) return 4;
    return 9;
  };
  return coins
    .map((c) => [score(c), c] as const)
    .filter(([s]) => s < 9)
    .sort((a, b) => a[0] - b[0] || Number(b[1].call) - Number(a[1].call))
    .slice(0, max)
    .map(([, c]) => c);
}

export const coinHref = (id: string) => `/coin/${encodeURIComponent(id)}`;

/** What a pasted address is, asked once and kept for the page. */
const asked = new Map<string, Promise<Resolved | null>>();
export function whatIs(v: string): Promise<Resolved | null> {
  if (!asked.has(v)) asked.set(v, resolve(v));
  return asked.get(v)!;
}

/** Where a lookup goes: a known coin, a coin address, a wallet, a Squads, or a ticker's coin page. */
export async function lookupHref(v: string): Promise<string | null> {
  const t = v.trim();
  if (!t) return null;
  if (looksLikeAddress(t)) {
    const r = await whatIs(t);
    if (r?.kind === 'wallet') return `/wallet/${encodeURIComponent(t)}`;
    if (r?.kind === 'squads') return `/checkup?a=${encodeURIComponent(t)}`;
    return coinHref(t);
  }
  const { coins } = await coinIndex();
  const m = matchCoins(coins, t, 1)[0];
  if (m) return coinHref(m.id);
  if (/^\$?[A-Za-z][A-Za-z0-9]{1,9}$/.test(t)) return coinHref(ticker(t));
  return null;
}
