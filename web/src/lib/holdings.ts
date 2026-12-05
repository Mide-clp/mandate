// Holdings (PLAN-v3 M3 and M5, S19): GET /api/wallets/{address}?since= (core/internal/holdings). The last visit is kept
// in this browser only and sent as since=; the core stores nothing about the visit.
import { api } from '$lib/api';
import type { CoinCall, CoinCondition } from '$lib/coin';

export type HoldingNote = { id: number; call: CoinCall | null; written_at: string | null; conditions: CoinCondition[] };
export type HoldingRow = {
  rank: number;
  mint: string;
  symbol: string;
  name: string;
  /** How much of the coin is held: a snapshot's sample wallet only. */
  amount?: number | null;
  value_usd: number | null;
  share: number | null;
  judged: boolean;
  why_not?: string;
  /** ready, writing, none (no note yet) or listed (SOL and stablecoins). */
  state: 'ready' | 'writing' | 'none' | 'listed';
  /** The note's worst condition state: broken, close, unknown or holds; empty with no note. */
  worst: '' | 'broken' | 'close' | 'unknown' | 'holds';
  tally: string;
  note: HoldingNote | null;
  /** The first broken condition's id, for its page and the prepared sale; null when none is broken. */
  broken_condition_id?: number | null;
};
export type HoldingChange = { symbol: string; mint: string; state: string; words: string; at: string };
export type HoldingsPage = {
  state: 'ready' | 'writing' | 'no_notes' | 'nothing' | 'empty' | 'sample_only' | 'limit';
  wallet: string;
  sentence: string;
  sub: string;
  read_at: string | null;
  checked_at: string | null;
  total_usd: number | null;
  total_of: number;
  count: number;
  shown: number;
  cap: number;
  capped: boolean;
  owner: boolean;
  demo: boolean;
  judged: HoldingRow[];
  listed: HoldingRow[];
  writing: number;
  since: { last_visit: string; changes: HoldingChange[] } | null;
  /** The snapshot's line when this is a snapshot's sample wallet (read-only, never read again). */
  snapshot?: string;
};

const visitKey = (address: string) => `mandate.visit.${address}`;

/** This browser's last visit to a wallet's Holdings, or null. */
export function lastVisit(address: string): string | null {
  try {
    return localStorage.getItem(visitKey(address));
  } catch {
    return null;
  }
}

/** Remembers this visit, in this browser only. */
export function rememberVisit(address: string, at = new Date()) {
  try {
    localStorage.setItem(visitKey(address), at.toISOString());
  } catch {
    /* private mode: no last visit next time */
  }
}

/** The demo wallet's Holdings are opened by this name (/wallet/sample, GET /api/wallets/sample), never by its address. */
export const SAMPLE_WALLET = 'sample';
/** Whether this copy has a sample wallet (/api/mode's checkup.sample_wallet). */
export const hasSampleWallet = (mode: unknown) => (mode as { checkup?: { sample_wallet?: boolean } } | null)?.checkup?.sample_wallet === true;

export const getHoldings = (address: string, since: string | null) =>
  api<HoldingsPage>(`/api/wallets/${encodeURIComponent(address)}${since ? `?since=${encodeURIComponent(since)}` : ''}`);
