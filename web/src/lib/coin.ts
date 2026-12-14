// The shapes of a coin's call and conditions, as the core sends them (core/internal/coinpage).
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
  /** When the call's week ends, and its result once it is in. */
  due_at?: string | null;
  marked?: { right: boolean; at: string } | null;
};

