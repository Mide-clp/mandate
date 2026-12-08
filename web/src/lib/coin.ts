// The coin door: GET /api/coins/{q} for a ticker or a mint (core/internal/coinpage).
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
export type CoinPast = { id: number; written_at: string | null; said_words: string; confidence: number; verdict: string; sha256: string };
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
  /** The ids of the note's conditions, by number. A condition's own page uses them. */
  condition_ids?: Record<string, number>;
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

/** The four condition states as the page prints them, each with its glyph. */
export const STATE: Record<string, [string, 'check' | 'alert' | 'cross' | 'clock']> = {
  holds: ['Within limit', 'check'],
  close: ['Close to its limit', 'alert'],
  broken: ['Broken', 'cross'],
  unknown: ['Could not check', 'clock']
};

// A broken condition: GET /api/coins/{q}/conditions/{id}.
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
    latest: boolean;
    others: number;
  };
  /** ok, miss or none. miss: a number did not match, so Mandate holds back the note and the doubter. */
  number_check: { state: 'ok' | 'miss' | 'none'; checked: number; matched: number; words: string; rows: NumberRow[] };
  sentence: string;
  sub: string;
  facts_base: string;
};

export const getCondition = (q: string, id: string | number) => api<ConditionPage>(`/api/coins/${encodeURIComponent(q)}/conditions/${encodeURIComponent(String(id))}`);

