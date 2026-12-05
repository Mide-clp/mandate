// The prepared sale (PLAN-v3 M7, HANDOFF S21): POST /api/sales works out the sale in code and, for the wallet signed
// in, returns the transaction unsigned. The person's own wallet shows it, signs it and sends it; Mandate never can.
// GET /api/sales/landed reads what the sent sale did on Solana.
import { api, send } from '$lib/api';

export type SaleSource = { from: string; at: string; detail: string; answer?: string };
export type SaleAmount = { raw: string; value: number; display: string; source: SaleSource };

export type SaleState =
  | 'ready'
  | 'sample'
  | 'sign_in'
  | 'not_broken'
  | 'not_held'
  | 'no_pool'
  | 'no_route'
  | 'jupiter'
  | 'solana'
  | 'refused'
  | 'sample_only'
  | 'limit';

export type Sale = {
  state: SaleState;
  sentence: string;
  sub?: string;
  sample: boolean;
  mint: string;
  symbol: string;
  wallet: string;
  sells?: SaleAmount;
  all: boolean;
  held_display?: string;
  usd?: SaleAmount;
  expected?: SaleAmount;
  least?: SaleAmount;
  drop?: { pct: number; display: string; max_pct: number; pool: string; pool_name: string; pool_usd: number; pool_line: string; source: SaleSource; jupiter_pct: number };
  pools?: { count: number; display: string; labels: string[]; source: SaleSource };
  fee?: { lamports: number; display: string; account_lamports: number; account_display?: string; source: SaleSource };
  why?: string;
  prepared_at?: string;
  expires_at?: string;
  transaction?: string;
  refusal?: { reason: string; sentence: string; detail?: string };
};

export type Landed = { state: 'waiting' | 'done' | 'failed'; signature: string; at: string | null; received?: SaleAmount; sold?: SaleAmount };

export const USDC = 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v';

/** wallet: an address, 'sample' for the sample wallet, or '' for none. */
export const prepareSale = (wallet: string, mint: string, condition: number) =>
  api<Sale>('/api/sales', send('POST', { wallet, mint, condition }));

export const saleLanded = (signature: string, mint: string, symbol: string) =>
  api<Landed>(`/api/sales/landed?signature=${encodeURIComponent(signature)}&in=${encodeURIComponent(mint)}&out=${USDC}&symbol=${encodeURIComponent(symbol)}`);

/** The unsigned transaction's bytes. */
export function txBytes(b64: string): Uint8Array {
  const s = atob(b64);
  const out = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i);
  return out;
}

/** Whether a wallet's error says the sale's time ran out (its recent blockhash is too old). */
export const tooOld = (e: unknown) => /blockhash|expired|too old/i.test(String((e as { message?: string })?.message ?? e));
