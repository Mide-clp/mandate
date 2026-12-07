// Activity: GET /api/activity (core/internal/activity), what Mandate did on the coins it has notes on, newest first:
// each note written, each daily check with what changed in it, each day calls were checked after 7 days.
// How it works' live facts: GET /api/guide.
import { api } from '$lib/api';

export type ActivityFilter = 'all' | 'notes' | 'checks' | 'results' | 'yours';
export type ActivityStep = {
  id: string;
  at: string;
  /** yours: what the signed-in person did (asked, had researched, added or took off the list), shown only to them. */
  kind: 'notes' | 'checks' | 'results' | 'research' | 'question' | 'review' | 'yours';
  glyph: string;
  tone?: 'broken';
  lead: string;
  rest: string;
  quiet?: string;
  signature?: string;
  link?: { label: string; href: string };
};
export type ActivityOut = {
  sentence: string;
  sub: string;
  empty: boolean;
  filter: ActivityFilter;
  counts: Partial<Record<ActivityFilter, number>>;
  steps: ActivityStep[];
  first_notes_at?: string;
  wallet?: string;
  data_by: string;
};

/** What Mandate did on the coins it researches in one wallet. */
export const getActivity = (wallet: string) => api<ActivityOut>(`/api/activity?wallet=${encodeURIComponent(wallet)}`);

/** The filters in the page's words. */
export const ACTIVITY_FILTERS: [ActivityFilter, string][] = [
  ['all', 'All'],
  ['notes', 'Notes'],
  ['checks', 'Daily checks'],
  ['results', 'Results']
];

export type GuideFacts = {
  daily_check_hour: number;
  batch_hour: number;
  batch_days: string[];
  notes_coingecko_calls_per_day: number;
  check_minutes: number;
  broken_after: number;
  horizon_days: number;
  checkups_per_day: number;
  max_daily_ai_usd: number;
  max_proposals_per_day: number;
  market_days: string[];
  /** Which holdings get research: the thresholds as they run. */
  holdings_rules?: { min_value: number; min_trades_24h: number; min_pool_usd: number; max_coins: number };
};

export const getGuide = () => api<GuideFacts>('/api/guide');

/** "every hour" for 60 minutes, "every 30 minutes" otherwise. */
export const every = (minutes: number) => (minutes === 60 ? 'every hour' : minutes % 60 === 0 ? `every ${minutes / 60} hours` : `every ${minutes} minutes`);
/** "11:00" for 11. */
export const hourUTC = (h: number) => String(h).padStart(2, '0') + ':00';
