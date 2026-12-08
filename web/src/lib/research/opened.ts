// The coins that this browser opened, newest first. Only this device keeps them (localStorage).
// For a visitor with no wallet, the lists show only these coins. A person never sees a coin they did not bring.
const KEY = 'mandate.opened';
const MAX = 40;
export type Opened = { mint: string; symbol: string; name: string; at: string };

export function openedCoins(): Opened[] {
  try {
    const x = JSON.parse(localStorage.getItem(KEY) ?? '[]');
    return Array.isArray(x) ? x.filter((c) => c && typeof c.mint === 'string') : [];
  } catch {
    return [];
  }
}

export function rememberOpened(c: { mint: string; symbol?: string | null; name?: string | null }) {
  if (!c.mint) return;
  try {
    const rest = openedCoins().filter((x) => x.mint !== c.mint);
    localStorage.setItem(KEY, JSON.stringify([{ mint: c.mint, symbol: c.symbol ?? '', name: c.name ?? '', at: new Date().toISOString() }, ...rest].slice(0, MAX)));
  } catch {
    /* Private mode: the browser keeps nothing. */
  }
}
