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
  "Mandate looked at the token's price, how easily it can be sold and who holds it. It also tested whether doing nothing would be better.",
  'Mandate proposed a fix. It waits in Squads for your signers to approve or reject.',
  'Your signers approved the fix in Squads and carried it out.',
  'The next check found the rule back within its limit.'
];

type Pill = { kind: '' | 'warn' | 'ok' | 'pen' | 'ink'; icon: GlyphName; text: string; short?: string; how: string };
// Endings, with the designer's glosses (prototype cases.js EXIT) where the design has one.
const ENDS: Record<string, Pill> = {
  declined: { kind: 'ink', icon: 'minus', text: 'No fix proposed', how: 'The agent decided a sale would do more harm than good, so it proposed nothing.' },
  held: { kind: 'warn', icon: 'pause', text: 'Stopped', how: "The agent's note used numbers with no source, so the agent stopped and proposed nothing." },
  guard_failed: { kind: '', icon: 'cross', text: 'A safety check failed', how: 'A safety check failed just before proposing, so nothing was proposed.' },
  rejected: { kind: '', icon: 'cross', text: 'Rejected', how: 'Your signers rejected the fix in Squads. Nothing was sold.' },
  recovered: { kind: 'ok', icon: 'check', text: 'Fixed itself', how: 'The rule came back within its limit by itself. Nothing was sold.' },
  expired: { kind: 'warn', icon: 'clock', text: 'Expired', how: 'Nobody signed the fix in time. Nothing was sold.' },
  fixed: { kind: 'ok', icon: 'check', text: 'Back within limit', how: 'Your signers approved the fix and carried it out. The rule was back within its limit at the next check.' },
  escalated: { kind: 'pen', icon: 'pen', text: 'Left to your signers', how: 'The agent could not pick a fix, so it asked your signers to decide.' },
  failed: { kind: '', icon: 'cross', text: 'Failed', how: 'Mandate could not finish looking into it, so nothing was proposed.' },
  skipped: { kind: 'ink', icon: 'minus', text: 'Skipped', how: 'A member told the agent not to look into this one.' },
  not_filed: { kind: 'ink', icon: 'minus', text: 'Not proposed', how: 'Mandate worked out a fix but did not put it in Squads.' }
};

/** The status pill and its plain gloss. need: signatures still missing on a fix waiting in Squads. */
export function pillOf(p: Problem, need = 0): Pill {
  if (!p.open) return { kind: 'ink', icon: 'check', text: 'Closed', how: endOf(p).how };
  if (p.proposal_status === 'filed' || p.proposal_status === 'approved')
    return { kind: 'pen', icon: 'pen', text: 'Fix waiting for signatures', short: 'Fix waiting', how: need > 0 ? `Open. The fix waits for ${need === 1 ? 'one more signature' : need + ' more signatures'} in Squads.` : 'Open. The fix waits for signatures in Squads.' };
  if (p.proposal_status === 'guard_failed') return { ...ENDS.guard_failed, how: 'Open. ' + ENDS.guard_failed.how };
  if (p.proposal_status === 'not_filed' || p.ending === 'not_filed') return { ...ENDS.not_filed, how: 'Open. ' + ENDS.not_filed.how };
  if (p.run_status === 'running') return { kind: 'ok', icon: 'dot', text: 'Being looked into', short: 'Looking into it', how: "Open. Mandate is looking at the token's price, how easily it can be sold and who holds it." };
  if (p.run_status === 'queued') return { kind: 'ink', icon: 'clock', text: 'Being looked into', short: 'Looked into next', how: 'Open. Mandate looks into this next. There is nothing for you to do yet.' };
  if (p.run_status === 'waiting') return { kind: 'warn', icon: 'clock', text: 'Waiting for you', how: 'Open. Mandate needs you to approve the AI fees before it looks into this.' };
  if (p.ending && ENDS[p.ending]) return { ...ENDS[p.ending], how: 'Open. ' + ENDS[p.ending].how };
  return { kind: 'warn', icon: 'alert', text: 'Open', how: 'Open. The rule is still outside its limit.' };
}

/** How a closed problem ended, in words: Fixed, Fixed itself, Rejected, Declined... */
export const endOf = (p: Problem): Pill => ENDS[p.ending === 'not_filed' && p.proposal_status === 'guard_failed' ? 'guard_failed' : (p.ending ?? 'fixed')] ?? ENDS.fixed;

/** "Stage 2 of 5: Looked into", the same words on every screen (review 1, finding 10). */
export const stageLine = (n: number) => `Stage ${Math.max(1, Math.min(5, n))} of 5: ${STAGES[Math.max(0, Math.min(4, n - 1))]}`;

export const stepText = (p: Problem) => {
  const s = STAGES[Math.max(0, Math.min(4, p.stage - 1))];
  return !p.open && p.ending && p.ending !== 'fixed' ? `Ended at: ${s.toLowerCase()}` : s;
};

/** "Too much in one token (JUP)": a problem is named by its rule, with the token the fix sells when it is about one. */
export const problemName = (p: Pick<Problem, 'metric'>, symbol?: string | null) => problemTitle(p, symbol);

/** The stage (1 to 5) of a station on a problem's way, as the API folds it (core/internal/api/problems.go stageOf). */
export const stageOfStation = (s: string) =>
  ['investigated', 'sized', 'guarded'].includes(s) ? 2 : s === 'proposed' ? 3 : s === 'signed' || s === 'executed' ? 4 : s === 'checked_again' ? 5 : 1;
