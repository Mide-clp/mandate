// The Record: GET /api/record (core/internal/callrecord). It holds every note that Mandate wrote.
// When a note is a week old, it also holds the 7-day result of its call.
import { api } from '$lib/api';
import type { Share } from '@platform/ui/components/rate';

export type RecordFilter = 'all' | 'right' | 'wrong' | 'broken';
/** One coin's two prices from one stored answer: then_* near the note's time, usd and at 7 days later.
 *  start_usd is the price in the note (0: none). The result does not use it. */
export type RecordPrice = { usd: number; at: string; json_path: string; then_usd: number | null; then_at: string | null; then_json_path: string | null; start_usd: number; response_hash: string };
export type RecordRow = {
  id: number;
  coin: { mint: string; symbol: string; name: string; coin_id?: string };
  coin_path: string;
  written_at: string;
  call: { benchmark: string; said: string; said_words: string; confidence: number } | null;
  since: { points: number; words: string; benchmark: string; at: string } | null;
  conditions: { total: number; within: number; close: number; broken: number; unknown: number; last_broke_at: string | null };
  after_7_days: {
    right: boolean;
    came: string;
    gap_points: number;
    words: string;
    source: 'coingecko_market' | 'onchain_ohlcv' | '';
    source_words: string;
    target_at: string;
    graded_at: string;
    token: RecordPrice;
    benchmark: RecordPrice;
  } | null;
  checked_on: string;
  waiting?: string;
};
export type RecordOut = {
  sentence: string;
  sub: string;
  recording_since: string | null;
  counts: { notes: number; conditions: number; broken_this_week: number; graded: number; right: number; wrong: number };
  rate: Share;
  rate_state: 'none' | 'counts' | 'rate';
  next_check_on?: string;
  first_notes_at?: string;
  /** After the time of the first note, before it exists: the notes in progress, and if the first ones failed. */
  first_writing?: number;
  first_failed?: boolean;
  first_line?: string;
  written_by_day: { day: string; notes: number }[];
  thirty_days: string;
  filter: RecordFilter;
  filters: Record<RecordFilter, number>;
  notes: RecordRow[];
  facts_base: string;
  data_by: string;
  /** One dot for each checked call: the coin's end against its benchmark, in points. */
  plot?: { id: number; coin: string; e7: number; right: boolean }[];
};

/** All of Mandate's calls, with no coin named. GET /api/record with no wallet gives it. A wallet's Record shows it as proof. */
export type Proof = {
  since: string | null;
  graded: number;
  right: number;
  rate: { k: number; n: number; min: number; value: number | null; lo: number | null; hi: number | null } | null;
  min: number;
  first_grade_on: string | null;
  line?: string;
  verify?: string;
};
export const getProof = () => api<Proof>('/api/record');

/** The Record. With a wallet, only the notes on the wallet's coins that Mandate researches. */
export const getRecord = (wallet?: string | null) => api<RecordOut>(`/api/record${wallet ? `?wallet=${encodeURIComponent(wallet)}` : ''}`);

export const FILTERS: [RecordFilter, string][] = [
  ['all', 'All'],
  ['right', 'Right'],
  ['wrong', 'Wrong'],
  ['broken', 'With a broken condition']
];

export const matches = (x: RecordRow, f: RecordFilter) =>
  f === 'right' ? !!x.after_7_days?.right : f === 'wrong' ? !!x.after_7_days && !x.after_7_days.right : f === 'broken' ? x.conditions.broken > 0 : true;
