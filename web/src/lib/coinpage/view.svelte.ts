// The coin page's data, read once by its layout (GET /api/coins/{q}) and shared with its four tabs.
import { getContext, setContext } from 'svelte';
import type { CoinPage } from '$lib/coin';

export class CoinView {
  q = $state('');
  p = $state<CoinPage | null>(null);
  err = $state<{ line: string; sub: string } | null>(null);
  loading = $state(true);
}

const KEY = Symbol('coin');
export const setCoinView = (v: CoinView) => setContext(KEY, v);
export const getCoinView = () => getContext<CoinView>(KEY);
