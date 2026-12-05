// Activity (S22, PLAN-v3 1b place 4): GET /api/activity (core/internal/activity), what Mandate did, newest first;
// for a signed-in member, the fixes waiting for signatures in Squads first. How it works' live facts: GET /api/guide.
import { api } from '$lib/api';
import type { GlyphName } from '$lib/ui/glyphs';

export type ActivityFilter = 'all' | 'wait' | 'notes' | 'checks';
export type ActivityStep = {
  id: string;
  at: string;
  kind: 'wait' | 'notes' | 'checks';
  glyph: GlyphName;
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
  waiting: ActivityStep[];
  steps: ActivityStep[];
  first_notes_at?: string;
  fixed: string;
  data_by: string;
};

export const getActivity = () => api<ActivityOut>('/api/activity');

/** The filters in the page's words (HANDOFF S22). */
export const ACTIVITY_FILTERS: [ActivityFilter, string][] = [
  ['all', 'All'],
  ['wait', 'Waiting for you'],
  ['notes', 'Notes'],
  ['checks', 'Daily checks']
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
};

export const getGuide = () => api<GuideFacts>('/api/guide');

/** "every hour" for 60 minutes, "every 30 minutes" otherwise. */
export const every = (minutes: number) => (minutes === 60 ? 'every hour' : minutes % 60 === 0 ? `every ${minutes / 60} hours` : `every ${minutes} minutes`);
/** "11:00" for 11. */
export const hourUTC = (h: number) => String(h).padStart(2, '0') + ':00';
