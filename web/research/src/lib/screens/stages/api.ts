/**
 * The pipeline by stage (core/internal/api/stages.go): GET /api/stages is the rail (every stage in flow order with its
 * switch state, today's and the week's counts, what waits and what runs, one plain line); GET /api/stages/{stage} is
 * a stage page (the same entry and its items in groups, only the essentials). Read only. Every sentence comes from the
 * core; the console formats figures and times only. Kept beside the screens so parallel branches never edit #lib/api.
 */
import { api } from '#lib/api';

export type FlowKey = 'find' | 'screen' | 'scout' | 'signoff' | 'research' | 'verdict' | 'portfolio' | 'themes';
/** Stages with a page under /stages (sign-off and Themes have their own screens). */
export type PageKey = Exclude<FlowKey, 'signoff' | 'themes'>;
export type StageTally = { in: number; passed: number | null; dropped: number | null };
export type TallyWords = { in: string; passed?: string; dropped?: string; waiting?: string };
export type RailStage = {
  key: FlowKey; label: string; help: string; side: boolean; ai: boolean;
  /** The stage's pause; sign-off never pauses, it carries `on` (Ask me before each deep dive). */
  paused: boolean; held?: string; state: string; on?: boolean;
  /** Off by default and never turned on (Themes): paused is true, but it reads Off, never Paused. */
  off?: boolean;
  today: StageTally; week: StageTally; waiting: number | null; running: number; words: TallyWords;
  /** "3 checked today, 2 passed, 1 dropped; 4 waiting for a check." */
  line: string;
  /** While every AI service its jobs may use is at its own cap or off: the core's Controls line ("Waiting: ..."). */
  service?: string;
};
/** The operator's own jobs held by an AI service's own cap or switch (13 Oct 2026). */
export type ServiceWaitBody = { count: number; sentence: string; pill: string; fix: string; until?: string; kinds: Record<string, number> };
export type StagesBody = { now: string; kill_switch: boolean; all_paused: boolean; stages: RailStage[]; service_wait?: ServiceWaitBody | null };
export type StageItem = {
  id: string; name: string; chain?: string; kind?: string; feed?: string;
  /** The one number that says most: money (unit usd), a score out of 100 (score), a count. */
  value: number | null; unit?: 'usd' | 'score' | 'count'; value_label?: string;
  why: string; reasons?: string[]; at: string; state: string; next: string; href?: string;
  /** The find's or the asset's labels in chip order (Meme, Protocol, ...); reason is why a feed listed it; thesis is the
   *  Scout's one line on why it could matter. */
  labels?: string[]; reason?: string; thesis?: string;
  candidate_id?: string; subject_id?: string; job_id?: string; bundle_id?: string; cost_usd?: number | null; chance?: number | null; error?: string;
};
export type StageGroup = { key: string; label: string; meta: string; total: number; items: StageItem[] };
export type FeedRow = {
  feed: string; label: string; help?: string; enabled: boolean; knob?: string;
  /** What the feed reads, in the core's plain words ("Paid DexScreener token profiles and top boosts ..."). */
  reads?: string;
  /** How often it checks, in minutes (its own knob). */
  every_minutes?: number;
  last_run: string | null; last_ok: string | null; last_error?: string; today: number; week: number;
};
export type Estimate = { usd: number | null; max_usd: number | null; typical: boolean; samples: number; text: string; each: string };
export type StagePage = { stage: RailStage; groups: StageGroup[]; feeds?: FeedRow[]; estimate?: Estimate };

export const getStages = () => api.get<StagesBody>('/api/stages');
export const getStagePage = (key: PageKey) => api.get<StagePage>(`/api/stages/${key}`);
