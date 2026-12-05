/**
 * The research flow as the operator walks it (12 Oct 2026; "each 'safety check, screened, picked for a deep dive' each
 * have their own page, with ability to turn them on and off"): Find new, Safety check, Scouting, Sign-off, Deep
 * research, Verdict, and Portfolio jobs and Themes beside the flow. One page per stage; the rail on every one of them. The keys
 * are the core's stable stage keys (GET /api/stages, GET /api/controls).
 */
import type { FlowKey, RailStage, ServiceWaitBody } from './api';
import { compactUsd } from '#lib/table/types';
import { money } from '#lib/screens/signoff/api';

export type FlowStep = {
  key: FlowKey;
  /** The screens.ts id of the stage's page. */
  screen: string;
  path: string;
  label: string;
  /** One plain line: what happens at this stage. */
  explain: string;
};

export const FLOW: FlowStep[] = [
  { key: 'find', screen: 'stage-find', path: '/research/admin/stages/find', label: 'Find new',
    explain: 'Data sources list new coins, tokens and protocols as they appear. Nothing is judged yet.' },
  { key: 'screen', screen: 'stage-screen', path: '/research/admin/stages/screen', label: 'Safety check',
    explain: 'Code checks each new idea for the basics: enough liquidity, enough holders, a clean contract. No AI, no cost.' },
  { key: 'scout', screen: 'stage-scout', path: '/research/admin/stages/scout', label: 'Initial screen',
    explain: 'Each idea that passed gets a quick AI read, its initial screen: high goes on to a deep dive, low is screened out.' },
  { key: 'signoff', screen: 'signoff', path: '/research/signoff', label: 'Research approvals',
    explain: 'You approve or pass before a highly rated idea gets its deep dive, which is the part that costs.' },
  { key: 'research', screen: 'stage-research', path: '/research/admin/stages/research', label: 'Deep research',
    explain: 'Several analysts build the case, a devil\'s advocate attacks it and a final review weighs it up.' },
  { key: 'verdict', screen: 'stage-verdict', path: '/research/admin/stages/verdict', label: 'Verdict',
    explain: 'Each finished report gets its evidence strength, then waits for you to add it to the watchlist or pass.' },
  { key: 'portfolio', screen: 'stage-portfolio', path: '/research/admin/stages/portfolio', label: 'Portfolio jobs',
    explain: 'Data snapshots, thesis checks and portfolio reviews for what you hold and watch. Beside the flow, not part of it.' },
  { key: 'themes', screen: 'themes', path: '/research/themes', label: 'Themes',
    explain: 'Notices when several coins move for one reason, writes the case and its invalidation, and sends its coins to your research approvals.' },
];

export const stepOf = (key: FlowKey) => FLOW.find((s) => s.key === key)!;
/** The stages beside the flow: they work on what you hold and watch, or feed the flow from the side. */
export const SIDE: FlowKey[] = ['portfolio', 'themes'];
/** The main flow (Portfolio jobs and Themes sit beside it). */
export const MAIN = FLOW.filter((s) => !SIDE.includes(s.key));
/** "Stage 2 of 6", or "Beside the flow". */
export const placeOf = (key: FlowKey) => {
  const i = MAIN.findIndex((s) => s.key === key);
  return i < 0 ? 'Beside the flow' : `Stage ${i + 1} of ${MAIN.length}`;
};

/** The rail station's figure and its caption: Find new counts today's finds; every other stage what waits there. */
export function stationFigure(s: RailStage): { n: number; caption: string } {
  if (s.key === 'find' || s.waiting === null) return { n: s.today.in, caption: `${s.words.in} today` };
  return { n: s.waiting, caption: s.words.waiting ?? 'waiting' };
}

/** A stage's state as one word for the rail: Paused, Held, Off (sign-off), Running or Idle, with its tone. */
export function stateWord(s: RailStage): { word: string; tone: 'paused' | 'held' | 'off' | 'live' | 'idle' } {
  // Themes is off until you switch it on (off, from the core): never turned on is a choice, not a pause.
  if (s.paused && s.off) return { word: 'Off', tone: 'off' };
  if (s.paused) return { word: 'Paused', tone: 'paused' };
  if (s.held) return { word: 'Held', tone: 'held' };
  // every AI service its jobs may use is at its own cap or off (13 Oct 2026): it runs, but its jobs wait
  if (s.service && s.running === 0) return { word: 'Waits for AI', tone: 'held' };
  if (s.key === 'signoff') return s.on ? { word: 'Asks you', tone: 'idle' } : { word: 'Off', tone: 'off' };
  if (s.running > 0) return { word: `${s.running} running`, tone: 'live' };
  return { word: 'Running', tone: 'idle' };
}

/** The one key number on a stage row, formatted: money (two decimals, three under a cent, as on Sign-off; compact from
 * $1k), a score out of 100 or a count. */
export function figureText(value: number | null | undefined, unit: string | undefined): string | null {
  if (value === null || value === undefined) return null;
  if (unit === 'usd') return value >= 1000 ? compactUsd(value).replace(/\.0(?=[kMB]$)/, '') : money(value);
  if (unit === 'score') return `${Math.round(value * 10) / 10}`;
  return String(value);
}

/** What needs the operator, from the rail: one line per thing, most urgent first, each with where to go. serviceWait
 * (GET /api/stages service_wait) adds your own jobs that wait for an AI service's cap or switch, with the core's fix. */
export function needsOperator(stages: RailStage[], serviceWait?: ServiceWaitBody | null): { key: string; text: string; href: string; tone: 'warn' | 'act' }[] {
  const by = (k: FlowKey) => stages.find((s) => s.key === k);
  const out: { key: string; text: string; href: string; tone: 'warn' | 'act' }[] = [];
  for (const s of stages) {
    if (s.paused && !s.off) out.push({ key: `paused-${s.key}`, text: `${s.label} is paused${s.waiting ? `; ${s.waiting} ${s.words.waiting ?? 'waiting'}` : ''}.`, href: stepOf(s.key).path, tone: 'warn' });
  }
  if (serviceWait && serviceWait.count > 0) {
    out.push({ key: 'service-caps', text: `${serviceWait.sentence} ${serviceWait.fix}${serviceWait.until ? `, or they start at ${serviceWait.until}` : ''}.`, href: '/research/admin/controls', tone: 'warn' });
  }
  const so = by('signoff');
  if (so?.waiting) out.push({ key: 'signoff', text: `${so.waiting} ${so.waiting === 1 ? 'idea waits' : 'ideas wait'} for your approval before ${so.waiting === 1 ? 'its' : 'their'} deep dive.`, href: '/research/signoff', tone: 'act' });
  const v = by('verdict');
  if (v?.waiting) out.push({ key: 'verdict', text: `${v.waiting} researched ${v.waiting === 1 ? 'asset waits' : 'assets wait'} for your Watch or Reject.`, href: '/research/admin/stages/verdict', tone: 'act' });
  const th = by('themes');
  if (th?.waiting) out.push({ key: 'themes', text: `${th.waiting} ${th.waiting === 1 ? 'theme waits' : 'themes wait'} for you to adopt or dismiss.`, href: '/research/themes', tone: 'act' });
  const r = by('research');
  if (r?.week.dropped) out.push({ key: 'research-failed', text: `${r.week.dropped} ${r.week.dropped === 1 ? 'deep dive' : 'deep dives'} stopped this week; each can try its failed step again.`, href: '/research/admin/stages/research', tone: 'warn' });
  return out;
}
