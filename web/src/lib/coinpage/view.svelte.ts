// The coin page's data, read once by its layout (GET /api/coin/{q}) and shared with its four tabs, with what the
// panel shows: one fact by its number, or one condition by its number.
import { getContext, setContext } from 'svelte';
import type { Desk } from '$lib/desk';

export type Panel = { kind: 'fact' | 'cond'; n: number } | null;

export class CoinView {
  q = $state('');
  d = $state<Desk | null>(null);
  err = $state<{ line: string; sub: string } | null>(null);
  loading = $state(true);
  panel = $state<Panel>(null);
  /** The page's base address, /coin/{q}. */
  get base() {
    return `/coin/${encodeURIComponent(this.q)}`;
  }
  /** A fact or a condition that opens the evidence panel's stored answer: its stored id, or the negative number. */
  sourceId(n: number) {
    const f = this.d?.facts.find((x) => x.n === n);
    if (!f) return null;
    if (f.id) return f.id;
    return f.response_hash ? -n : null;
  }
}

const KEY = Symbol('coin');
export const setCoinView = (v: CoinView) => setContext(KEY, v);
export const getCoinView = () => getContext<CoinView>(KEY);
