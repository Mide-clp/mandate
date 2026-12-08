// Holdings: GET /api/wallets/{address}?since= (core/internal/holdings).
// Only this browser keeps the last visit, and sends it as since=. The core stores nothing about the visit.
import { api } from '$lib/api';
import { ddt } from '$lib/desk';
import type { CoinCall, CoinCondition } from '$lib/coin';

export type HoldingNote = { id: number; call: CoinCall | null; written_at: string | null; conditions: CoinCondition[] };
export type HoldingRow = {
  rank: number;
  mint: string;
  symbol: string;
  name: string;
  value_usd: number | null;
  share: number | null;
  judged: boolean;
  why_not?: string;
  reason?: 'stablecoin' | 'wrapped_sol' | string;
  /** The daily review of this holding, once there is one. */
  review?: { status: 'steady' | 'look' | 'needs_you' | string; line: string } | null;
  /** Until its note exists: ready, writing, queued or waiting. */
  note_state?: 'ready' | 'writing' | 'queued' | 'waiting' | string;
  /** ready, writing, none (no note yet) or listed (SOL and stablecoins). */
  state: 'ready' | 'writing' | 'none' | 'listed';
  /** The note's worst condition state: broken, out (outside its limit), unknown or holds. Empty when there is no note. */
  worst: '' | 'broken' | 'out' | 'unknown' | 'holds';
  tally: string;
  note: HoldingNote | null;
  /** The first broken condition's id; null when none is broken. */
  broken_condition_id?: number | null;
  /** In a kept team's treasury: the rule that this coin breaks, or the suggestion that waits on it. */
  tie?: { kind: 'rule' | 'proposal' | 'condition'; line: string; rule_number?: number | null; proposal_number?: number | null } | null;
};
export type HoldingChange = { symbol: string; mint: string; state: string; words: string; at: string };
export type HoldingsPage = {
  state: 'ready' | 'writing' | 'no_notes' | 'nothing' | 'empty' | 'unavailable' | 'limit';
  wallet: string;
  sentence: string;
  sub: string;
  read_at: string | null;
  /** Empty when the read is fresh. Otherwise why Mandate shows an older read, e.g. today's wallet reads are used. */
  read_note?: string;
  /** With the note that today's wallet reads are used: when they start again (the next 00:00 UTC). */
  resets_at?: string;
  checked_at: string | null;
  total_usd: number | null;
  total_of: number;
  count: number;
  shown: number;
  cap: number;
  capped: boolean;
  owner: boolean;
  judged: HoldingRow[];
  listed: HoldingRow[];
  writing: number;
  since: { last_visit: string; changes: HoldingChange[] } | null;
  /** One sentence, made in code, that says how many coins have no research and why. */
  skipped?: string;
  left_out?: LeftOut[];
  rules?: { min_value: number; min_trades_24h: number; min_pool_usd: number; max_coins: number };
  counts?: { total: number; researched: number; stablecoin: number; wrapped_sol: number; delisted: number; market: number; value: number; cap: number };
  /** The whole wallet, read once a day. */
  book_review?: { text: string; at: string } | null;
};
export type LeftOut = { mint: string; symbol: string; name?: string; value_usd: number | null; rule: 'value' | 'market' | 'delisted' | 'cap' | string; detail: string; anyway: boolean; trades_24h?: number; pool_usd?: number };

const visitKey = (address: string) => `mandate.visit.${address}`;

/** This browser's last visit to a wallet's Holdings, or null. */
export function lastVisit(address: string): string | null {
  try {
    return localStorage.getItem(visitKey(address));
  } catch {
    return null;
  }
}

/** Keeps this visit in this browser only. */
export function rememberVisit(address: string, at = new Date()) {
  try {
    localStorage.setItem(visitKey(address), at.toISOString());
  } catch {
    /* private mode: no last visit next time */
  }
}

/** GET /api/squads/{address}/coins: the wallet answer, plus kept and the tie of each row. */
export const getTreasuryCoins = (squads: string) => api<HoldingsPage & { kept?: boolean }>(`/api/squads/${encodeURIComponent(squads)}/coins`);

export const getHoldings = (address: string, since: string | null) =>
  api<HoldingsPage>(`/api/wallets/${encodeURIComponent(address)}${since ? `?since=${encodeURIComponent(since)}` : ''}`);

/** How fresh a wallet's holdings are, in the same words on each page: "read from Solana 7 Dec, 12:23 UTC".
 *  Before the first read: "not read from Solana yet". The time is the wallet's last read (read_at), not the page's. */
export const readWords = (at: string | null | undefined) => (at ? `read from Solana ${ddt(at)}` : 'not read from Solana yet');
