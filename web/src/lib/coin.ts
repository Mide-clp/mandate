// The coin door (PLAN-v3 M4): GET /api/coins/{q} for a ticker or a mint (core/internal/coinpage).
import { api } from '$lib/api';

export type CoinFact = { id: number; measure?: string; name: string; label: string; value: number | null; text?: string | null; unit: string; display: string; as_of: string; source: string; response_hash?: string; json_path?: string; formula?: string };
export type CoinCondition = {
  n: number;
  sentence: string;
  measure: string;
  op: string;
  unit: string;
  limit: { value: number | null; text?: string | null; display: string };
  last_read: { display: string; value: number | null; text?: string | null; fact_id: number | null; at: string | null };
  /** holds, close, broken or unknown (printed Within limit, Close to its limit, Broken, Could not check). */
  state: 'holds' | 'close' | 'broken' | 'unknown' | string;
  state_words: string;
  state_why?: string;
  changed_at: string | null;
  why: string;
  fact_ids: number[];
};
export type CoinCall = {
  benchmark: string;
  said: string;
  said_words: string;
  confidence: number;
  horizon_days: number;
  band_points: number;
  grade_sentence: string;
  graded_on: string;
};
export type CoinNote = {
  id: number;
  token: { mint: string; symbol: string; name: string };
  verdict: string;
  call: CoinCall | null;
  written_at: string | null;
  written_words: string;
  case: string;
  case_against: string;
  conditions: CoinCondition[];
  facts: CoinFact[];
  sha256: string;
};
export type CoinPast = { id: number; written_at: string | null; said_words: string; confidence: number; verdict: string; sha256: string; fingerprint_signature?: string };
export type CoinMeasure = { id: string; label: string; unit: string; value: number | null; text?: string; display: string; as_of: string | null; why?: string; response_hash?: string; endpoint?: string; json_path?: string; how?: string };
export type CoinPage = {
  state: 'note' | 'measures' | 'not_found' | 'not_solana';
  q: string;
  mint: string;
  symbol: string;
  name: string;
  sentence: string;
  sub: string;
  note: CoinNote | null;
  /** The note's conditions' ids by their number, for a condition's own page (S20). */
  condition_ids?: Record<string, number>;
  fingerprint_state: 'on_solana' | 'waiting' | 'none';
  fingerprint_words: string;
  fingerprint_at: string | null;
  fingerprint_signature?: string;
  since: { points: number; words: string; benchmark: string; at: string } | null;
  writing: boolean;
  writing_since?: string;
  past: CoinPast[];
  measures: CoinMeasure[];
  measures_from: 'collected' | 'read' | 'none' | '';
  measures_at: string | null;
  facts_base: string;
};

export const getCoin = (q: string) => api<CoinPage>(`/api/coins/${encodeURIComponent(q)}`);

/** The four condition states as the page prints them (HANDOFF 5 Dec, S18), each with its glyph. */
export const STATE: Record<string, [string, 'check' | 'alert' | 'cross' | 'clock']> = {
  holds: ['Within limit', 'check'],
  close: ['Close to its limit', 'alert'],
  broken: ['Broken', 'cross'],
  unknown: ['Could not check', 'clock']
};

/** A Solana transaction in an explorer. */
export const explorerTx = (sig: string) => `https://solscan.io/tx/${encodeURIComponent(sig)}`;

// A broken condition (HANDOFF S20): GET /api/coins/{q}/conditions/{id}.
export type DayCheck = { at: string; day: string; value: number | null; text?: string | null; display: string; state: string; state_words: string; why?: string; fact_id: number | null };
export type NumberRow = { text: string; part: string; number: string; where: string; from: string; fact_id: number | null; matches: boolean };
export type ConditionPage = {
  mint: string;
  symbol: string;
  name: string;
  id: number;
  condition: CoinCondition;
  changed_at: string | null;
  was_broken: boolean;
  checks: DayCheck[];
  note: {
    id: number;
    call: CoinCall | null;
    written_at: string | null;
    written_words: string;
    case: string;
    doubter: string;
    fingerprint_state: 'on_solana' | 'waiting' | 'none';
    fingerprint_words: string;
    fingerprint_at: string | null;
    fingerprint_signature?: string;
    latest: boolean;
    others: number;
  };
  /** ok, miss (a number did not match: the note and the doubter are held back) or none. */
  number_check: { state: 'ok' | 'miss' | 'none'; checked: number; matched: number; words: string; rows: NumberRow[] };
  sentence: string;
  sub: string;
  facts_base: string;
};

export const getCondition = (q: string, id: string | number) => api<ConditionPage>(`/api/coins/${encodeURIComponent(q)}/conditions/${encodeURIComponent(String(id))}`);

/** A condition's own page. */
export const conditionHref = (q: string, id: number) => `/coin/${encodeURIComponent(q)}/broken/${id}`;
