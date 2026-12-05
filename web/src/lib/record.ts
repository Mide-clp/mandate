// The Record: GET /api/record (core/internal/callrecord), every note Mandate itself has written and the
// 7-day result of each call once the note is a week old; GET /api/watchset, how the 60 coins were chosen.
import { api } from '$lib/api';
import type { Share } from '@platform/ui/components/rate';

export type RecordFilter = 'all' | 'right' | 'wrong' | 'broken';
/** One coin's two prices from one stored answer: then_* nearest the writing, usd and at 7 days later. start_usd is the
 *  price the note itself stated when it was written (0: none); the result does not use it. */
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
  fingerprint: { state: 'on_solana' | 'waiting' | 'none'; signature?: string; at: string | null };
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
  /** before the first note, once its time has passed: notes being written, and whether the first ones failed */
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
  /** One dot a checked call: where the coin ended against its benchmark, in points. */
  plot?: { id: number; coin: string; e7: number; right: boolean }[];
};

/** The Record; with a wallet, only the notes on the coins Mandate researches in it. */
export const getRecord = (wallet?: string | null) => api<RecordOut>(`/api/record${wallet ? `?wallet=${encodeURIComponent(wallet)}` : ''}`);

export type WatchCoin = { rank: number; coin_id: string; symbol: string; name: string; mint: string; batch_day: number; batch_date: string };
export type Watchset = {
  frozen: boolean;
  rule: string;
  drop_rule: string[];
  sentence: string;
  freezes_at: string;
  frozen_at: string | null;
  mint_source: string;
  source: { markets_url: string; markets_response_hash: string; coin_list_response_hash: string; category_response_hashes: Record<string, string> } | null;
  coins: WatchCoin[];
  data_by: string;
};

export const getWatchset = () => api<Watchset>('/api/watchset');

/** The filters in the page's words. */
export const FILTERS: [RecordFilter, string][] = [
  ['all', 'All'],
  ['right', 'Right'],
  ['wrong', 'Wrong'],
  ['broken', 'With a broken condition']
];

export const matches = (x: RecordRow, f: RecordFilter) =>
  f === 'right' ? !!x.after_7_days?.right : f === 'wrong' ? !!x.after_7_days && !x.after_7_days.right : f === 'broken' ? x.conditions.broken > 0 : true;
