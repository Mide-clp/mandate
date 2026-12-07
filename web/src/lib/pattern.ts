// Your pattern: the exit that would have made the signed-in wallet the most on its own trades, and the sales that
// follow it. Only the signed-in wallet's own; signed out the core answers sign_in and no sale.
import { api } from '$lib/api';

export type Hit = {
  mint: string;
  symbol: string;
  share: number;
  reason: 'gain' | 'stop' | 'time' | 'condition' | string;
  heading: string;
  line: string;
  entry_usd: number;
  price_usd: number;
  since: string;
};

export type Pattern = {
  state: 'reading' | 'ready' | 'few' | 'none' | 'failed' | 'sign_in' | 'limit' | string;
  sentence: string;
  sub?: string;
  words?: string;
  more_sol?: number;
  trades: number;
  beat?: number;
  sure?: string;
  sure_line?: string;
  from?: string;
  to?: string;
  others?: { key: string; words: string; more_sol: number; say: string; beat: number }[];
  found_at?: string;
  hits: Hit[];
  wallet: string;
};

type Src = { from: string; at: string; detail: string };
type Amount = { raw?: string; value: number; display: string; source?: Src };

/** A prepared sale (POST /api/sales/pattern): its numbers and, when ready, the unsigned transaction. */
export type Sale = {
  state: 'ready' | 'numbers' | 'sign_in' | 'not_broken' | 'not_held' | 'no_pool' | 'no_route' | 'jupiter' | 'solana' | 'refused' | 'unavailable' | 'limit' | 'not_hit' | string;
  sentence: string;
  sub?: string;
  line?: string;
  mint: string;
  symbol: string;
  sells?: Amount;
  all: boolean;
  held_display?: string;
  usd?: Amount;
  expected?: Amount;
  least?: Amount;
  drop?: { pct: number; display: string; max_pct: number; pool_line: string; jupiter_pct: number };
  pools?: { count: number; display: string; labels: string[] };
  fee?: { lamports: number; display: string; account_display?: string };
  why?: string;
  prepared_at?: string;
  expires_at?: string;
  transaction?: string;
  refusal?: { sentence: string };
};

export type Landed = { state: 'waiting' | 'done' | 'failed' | string; signature: string; at: string | null; received?: Amount; sold?: Amount };

// one read a page load: the wallet page and each coin's Yours block share it
let kept: { wallet: string; at: number; p: Promise<Pattern> } | null = null;

export function getPattern(wallet: string, fresh = false): Promise<Pattern> {
  if (!fresh && kept && kept.wallet === wallet && Date.now() - kept.at < 60_000) return kept.p;
  const p = api<Pattern>(`/api/sales/pattern?wallet=${encodeURIComponent(wallet)}`);
  kept = { wallet, at: Date.now(), p };
  p.catch(() => (kept = null));
  return p;
}

export const prepareSale = (wallet: string, mint: string) =>
  api<Sale>('/api/sales/pattern', { method: 'POST', body: JSON.stringify({ wallet, mint }) });

export const landed = (s: Sale, signature: string) =>
  api<Landed>(`/api/sales/landed?signature=${encodeURIComponent(signature)}&in=${encodeURIComponent(s.mint)}&out=EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v&symbol=${encodeURIComponent(s.symbol)}`);

/** The transaction's bytes from the core's base64. */
export function txBytes(b64: string): Uint8Array {
  const s = atob(b64);
  const out = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i);
  return out;
}
