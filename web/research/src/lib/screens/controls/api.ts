/**
 * Pause controls (core/internal/api/controls.go, migration 0032): one switch per section of the pipeline and Pause
 * everything. Every sentence, the state line and the confirm copy come from the core; the console formats nothing but
 * the clock. Stage keys are stable: all, find, screen, scout, research, verdict, portfolio, themes.
 * Kept beside the screen so parallel branches never edit the same lines of #lib/api.
 */
import { api } from '#lib/api';

export type StageKey = 'all' | 'find' | 'screen' | 'scout' | 'research' | 'verdict' | 'portfolio' | 'themes' | 'lead' | 'asks';
/** Themes' switch is the knob themes_enabled, off until you turn it on, so it never counts as a pause in the top bar. */
export const STAGE_KEYS: StageKey[] = ['all', 'find', 'screen', 'scout', 'research', 'verdict', 'portfolio', 'themes', 'lead', 'asks'];
export type ConfirmCopy = { kind: string; title: string; body: string; confirm: string; back_out: string };
export type StageView = {
  key: StageKey; label: string; help: string; kinds: string[]; stops: string; ai: boolean;
  paused: boolean; by?: string; at?: string; note?: string;
  /** Off by default and never turned on (Themes): paused is true, but it reads Off, never as a pause. */
  off?: boolean;
  /** Set while the stage runs but something above holds it (everything paused, the mandate stopped). */
  held?: string;
  /** What waits behind it; null when nothing queues (Find new). */
  queued: number | null; behind: string;
  /** "Running", "Paused by you at 14:02 UTC". */
  state: string;
  /** The dialog for the next change: pause when running, resume when paused. */
  confirm: ConfirmCopy;
  /** Set while every AI service one of its kinds may use is at its own cap or turned off (the core's words). */
  service?: ServiceWait;
  /** Set while it runs on another AI service than its step's first, because that one is at its cap or off. */
  moved?: ServiceMove;
} & StageBudget;
/**
 * A stage that moved to another AI service (13 Oct 2026): the services before the one that runs are at their own cap
 * (capped) or turned off (off). sentence: "DeepSeek reached its cap and Anthropic is off; deep dives now run on Gemini
 * 3.8 Flash." auto: the automatic fallback added it after the step's own list.
 */
export type ServiceMove = {
  kind: string; stage: string; task: string; capped: string[]; off: string[]; to: string; to_model: string; to_name: string; auto: boolean;
  ratio: number; sentence: string;
};
/** One link of a step's effective chain: runs, ready, daily_cap, monthly_cap, off, row_off, cannot. */
export type ChainLink = { provider: string; model: string; name: string; service: string; auto: boolean; state: string; why?: string };
/** A step's chain as Controls shows it: "Research runs on Gemini 3.8 Flash: DeepSeek reached its cap and Anthropic is off." */
export type StepChain = { task: string; label: string; links: ChainLink[]; runs: number; sentence: string };
/**
 * A stage held by the AI services' own caps or switches (13 Oct 2026). waiting is the row's line: "Waiting: $0.69
 * left, but DeepSeek's own $2.00 daily cap is reached and Anthropic is off. Raise DeepSeek's cap or turn Anthropic
 * on, or it starts again at 00:00 UTC (1:00 pm NZ)."
 */
export type ServiceWait = {
  waiting: string; short: string; fix: string; pill: string; until?: string; resets_at?: string | null;
  capped: string[]; off: string[]; kinds: string[];
};
/**
 * One AI service beside the stage budgets: its switch, today's spend against its own daily cap (and the month's
 * against a monthly cap), the credit it reports, all in the core's words. used is the meter (0 to 1), null with no
 * daily cap. state: on, off, daily_cap, monthly_cap.
 */
export type ServiceCap = {
  provider: string; name: string; enabled: boolean; daily_cap_usd: number | null; monthly_cap_usd: number | null;
  spent_today_usd: number; spent_month_usd: number; credit_text?: string; credit_at?: string | null;
  state: 'on' | 'off' | 'daily_cap' | 'monthly_cap'; spent: string; month?: string; line: string; used: number | null;
};
/** The operator's own jobs held by the services (GET /api/needs_you and /api/stages service_wait). */
export type YourServiceWait = { count: number; sentence: string; pill: string; fix: string; until?: string; kinds: Record<string, number> };
/**
 * A stage's daily AI budget against today's spend (migration 0033). A stage with no AI (ai false) has none: the
 * figures are null and the row says "No AI, no cost". at_budget: today's spend reached it, so the stage waits for the
 * reset while its switch still reads Running (the operator did not pause it).
 */
export type StageBudget = {
  budget_usd?: number | null; spent_usd?: number | null; left_usd?: number | null; at_budget?: boolean; resets_at?: string | null;
  /** "$0.01 of $0.10 today". */
  spent?: string;
  /** While a budget holds it or one of its kinds: "Scouting reached its $0.10 for today, so it waits until 00:00 UTC (1:00 pm NZ)." */
  waiting?: string;
  /** The body of the change dialog. */
  edit?: string;
};
/** The daily cap beside the stage budgets, for the Pause everything row. */
export type BudgetBoard = {
  daily_usd: number; spent_usd: number; counted_usd: number; sum_usd: number; over: boolean; at_cap: boolean;
  at_cap_mode: 'wait' | 'stop'; resets_at: string; resets: string; sentence: string; warning?: string;
};
export type ControlsBoard = {
  kill_switch: boolean; any_paused: boolean; paused: StageKey[]; sentence: string; running: number;
  all: StageView; stages: StageView[]; signoff: { on: boolean; waiting: number };
  budget?: BudgetBoard;
  /** The AI services and their own caps (13 Oct 2026); resets is when the day turns, "00:00 UTC (1:00 pm NZ)". */
  services?: ServiceCap[]; resets?: string;
  /** "Move to another AI service when one reaches its cap" (the setting ai_fallback), and each step's chain now. */
  fallback?: boolean; chains?: StepChain[];
};
export type StageAnswer = { stage: StageView; changed: boolean };

export const getControls = () => api.get<ControlsBoard>('/api/controls');
export const getStage = (key: StageKey) => api.get<StageView>(`/api/controls/${key}`);
export type BudgetAnswer = { stage: StageView; changed: boolean; budget: BudgetBoard };
export const putStageBudget = (key: StageKey, usd: number) => api.put<BudgetAnswer>(`/api/controls/${key}/budget`, { usd });

/** Money in the controls words: two decimals, three only under a cent ("$0.10", "$1.70", "$0.004"). */
export function money(x: number | null | undefined): string {
  if (x === null || x === undefined || !Number.isFinite(x)) return 'n/a';
  return x > 0 && x < 0.01 ? `$${x.toFixed(3)}` : `$${x.toFixed(2)}`;
}

export const postStage = (key: StageKey, paused: boolean, note?: string) =>
  api.post<StageAnswer>(`/api/controls/${key}/${paused ? 'pause' : 'resume'}`, note ? { note } : {});

/** Settings rows that mean a section is paused, for the top bar mark (GET /api/settings, already loaded by the shell). */
export function pausedFromSettings(rows: { key: string; value: unknown }[] | undefined): StageKey[] {
  const out: StageKey[] = [];
  for (const r of rows ?? []) {
    if (r.key === 'feeds_enabled' && r.value === false) out.push('find');
    const m = /^pause_(\w+)$/.exec(r.key);
    if (m && (STAGE_KEYS as string[]).includes(m[1]) && (r.value as { paused?: boolean } | null)?.paused === true) out.push(m[1] as StageKey);
  }
  return out;
}
