import { problemTitle } from './words';
// Problems (S07, S08): a broken rule from found to back within its limit, named by its rule. The API gives codes
// (GET /api/problems: stage 1 to 5, ending, run and proposal status); the words for them live here.
import type { GlyphName } from './ui/glyphs';

export type Problem = {
  id: number;
  line_id: number;
  metric: string;
  name: string;
  rule: string;
  open: boolean;
  opened_at: string;
  closed_at: string | null;
  station: string;
  stage: number;
  status: string;
  ending: string | null;
  cost_usd: number;
  run_id: number | null;
  run_status: string | null;
  decision: string | null;
  proposal_id: number | null;
  proposal_status: string | null;
  approvals: number | null;
  symbol: string | null;
};

export const STAGES = ['Found', 'Looked into', 'Fix waiting', 'Signed', 'Back within limit'];
export const STAGE_SAY = [
  'Mandate saw the rule outside its limit on 3 checks in a row.',
  'The agent checked prices, liquidity and holders, argued against itself and wrote a note.',
  'A fix waits in Squads for your signers.',
  'Your signers signed and carried it out in Squads.',
  'The next check found the rule inside its limit.'
];

type Pill = { kind: '' | 'warn' | 'ok' | 'pen' | 'ink'; icon: GlyphName; text: string; short?: string; how: string };
// Endings, with the designer's glosses (prototype cases.js EXIT) where the design has one.
const ENDS: Record<string, Pill> = {
  declined: { kind: 'ink', icon: 'minus', text: 'Declined', how: 'The agent decided a fix would do more harm than good.' },
  held: { kind: 'warn', icon: 'pause', text: 'Held', how: "The agent's note used numbers it could not source, so it stopped." },
  guard_failed: { kind: '', icon: 'cross', text: 'Failed a check', how: 'A safety check failed just before filing, so nothing was sent to sign.' },
  rejected: { kind: '', icon: 'cross', text: 'Rejected', how: 'The signers said no in Squads.' },
  recovered: { kind: 'ok', icon: 'check', text: 'Fixed itself', how: 'The rule was back inside its limit at the next check.' },
  expired: { kind: 'warn', icon: 'clock', text: 'Expired', how: 'Nobody signed in time.' },
  fixed: { kind: 'ok', icon: 'check', text: 'Fixed', how: 'Signed, done and checked again.' },
  escalated: { kind: 'pen', icon: 'pen', text: 'Asked the signers', how: 'The agent asked the signers to decide, without a fix.' },
  failed: { kind: '', icon: 'cross', text: 'Failed', how: 'Looking into it failed, so nothing was proposed.' },
  skipped: { kind: 'ink', icon: 'minus', text: 'Skipped', how: 'A member chose not to have the agent look into it.' },
  not_filed: { kind: 'ink', icon: 'minus', text: 'Not sent to Squads', how: 'The agent chose a fix, but it was not sent to Squads.' }
};

/** The status pill and its plain gloss. need: signatures still missing on a fix waiting in Squads. */
export function pillOf(p: Problem, need = 0): Pill {
  if (!p.open) return ENDS[p.ending === 'not_filed' && p.proposal_status === 'guard_failed' ? 'guard_failed' : (p.ending ?? 'fixed')] ?? ENDS.fixed;
  if (p.proposal_status === 'filed' || p.proposal_status === 'approved')
    return { kind: 'pen', icon: 'pen', text: 'Waiting for a signature', short: 'Waiting', how: need > 0 ? `Open, waiting for ${need === 1 ? 'a signature' : need + ' signatures'}.` : 'Open, waiting for a signature.' };
  if (p.proposal_status === 'guard_failed') return { ...ENDS.guard_failed, how: 'Open. ' + ENDS.guard_failed.how };
  if (p.proposal_status === 'not_filed' || p.ending === 'not_filed') return { ...ENDS.not_filed, how: 'Open. ' + ENDS.not_filed.how };
  if (p.run_status === 'running' || p.run_status === 'queued') return { kind: 'ok', icon: 'dot', text: 'Running', how: 'Open. The agent is checking prices, liquidity and holders.' };
  if (p.run_status === 'waiting') return { kind: 'warn', icon: 'clock', text: 'Waiting for you', how: 'Open. Looking into it waits for you to approve its cost.' };
  if (p.ending && ENDS[p.ending]) return { ...ENDS[p.ending], how: 'Open. ' + ENDS[p.ending].how };
  return { kind: 'warn', icon: 'alert', text: 'Open', how: 'Open. The rule is still outside its limit.' };
}

export const stepText = (p: Problem) => {
  const s = STAGES[Math.max(0, Math.min(4, p.stage - 1))];
  return !p.open && p.ending && p.ending !== 'fixed' ? `Ended at: ${s.toLowerCase()}` : s;
};

/** "Too much in one token (JUP)": a problem is named by its rule, with the token the fix sells when it is about one. */
export const problemName = (p: Pick<Problem, 'metric'>, symbol?: string | null) => problemTitle(p, symbol);

/** The stage (1 to 5) of a station on a problem's way, as the API folds it (core/internal/api/problems.go stageOf). */
export const stageOfStation = (s: string) =>
  ['investigated', 'sized', 'guarded'].includes(s) ? 2 : s === 'proposed' ? 3 : s === 'signed' || s === 'executed' ? 4 : s === 'checked_again' ? 5 : 1;
