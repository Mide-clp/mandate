/**
 * Research and theses from the book, in words (pure). Every reason and budget sentence is the core's; this file only
 * puts them in the confirm's order: what it does, what it costs, where its budget stands. Research notes, never advice.
 */
import type { PositionRow, PositionsView, ReviewItem, ReviewSettings, ReviewStatus } from './review-api';
import { costWords, ago } from '#lib/screens/watchlist/words';

/** A cost as the confirms say it: "about 14 cents", "under a cent", "about $1.20"; null when not sized. */
export const money = (usd: number | null | undefined) => (usd === null || usd === undefined ? null : costWords(String(usd)));

/** The research state on a position's row: where its deep dive is, or how old its newest research is. */
export function researchLine(r: PositionRow, now = Date.now()): string {
  if (r.open) return r.open.status === 'running' ? 'Deep dive running now' : 'Deep dive queued';
  if (!r.researchable) return 'Nothing to research';
  if (!r.last_researched) return 'No research yet';
  return `Researched ${ago(r.last_researched, now)}`;
}

/** The thesis confirm: Build thesis (nothing stands in this book) or Rebuild thesis (a proposed successor). */
export function thesisCopy(r: PositionRow, v: PositionsView) {
  const est = v.thesis_estimate?.usd ?? null;
  const cost = money(est);
  const costLine = cost ? `It usually costs ${cost} at recent sizes, from the Portfolio jobs budget.` : 'It is paid from the Portfolio jobs budget; there are not enough recent builds to size it yet.';
  const budget = v.thesis_budget?.sentence ?? '';
  if (r.thesis.action === 'rebuild') {
    return {
      title: `Rebuild ${r.ticker}'s thesis for the ${v.book} book?`,
      body: `A new version is built from the newest research and proposed: version ${r.thesis.version ?? 1} stands until you accept the new one on the asset page. ${costLine} ${budget}`.trim(),
      confirm: 'Rebuild thesis',
    };
  }
  return {
    title: `Build ${r.ticker}'s thesis for the ${v.book} book?`,
    body: `It reads the newest research and the data snapshot and writes the claim, its targets and its invalidation conditions, checked every night. ${costLine} ${budget}`.trim(),
    confirm: r.thesis.label || 'Build thesis',
  };
}

/** Research all positions: the total, the budget's room, and one row per position. */
export function batchResearchCopy(v: PositionsView) {
  const n = v.research.count;
  const total = money(v.research.total_usd);
  const parts: string[] = [];
  if (!n) parts.push(v.research_block || 'No position can take a deep dive now, so nothing is sent.');
  else parts.push(total ? `${n} deep dive${n === 1 ? '' : 's'} cost ${total} together at last week's sizes, from the Deep research budget.` : `${n} deep dive${n === 1 ? ' is' : 's are'} queued in your queue.`);
  const b = v.research_budget;
  if (n && b && b.fits >= 0 && b.fits < n) parts.push(`Today's Deep research budget starts about ${b.fits} of them; the rest wait in the queue until the reset${b.until ? ` at ${b.until}` : ''}.`);
  else if (n && b?.sentence) parts.push(b.sentence);
  if (n && v.research.skipped) parts.push(`${v.research.skipped} position${v.research.skipped === 1 ? ' is' : 's are'} left out, as each row says.`);
  const rows = v.positions.map((r) => ({ label: r.ticker, value: r.why ? shortWhy(r.why) : (money(r.cost_usd) ?? 'not sized yet') + (r.kind === 'stock' ? ', stock' : '') }));
  return { title: n ? `Research ${n} position${n === 1 ? '' : 's'}?` : 'Nothing to research now', body: parts.join(' '), rows, confirm: n ? `Research ${n}` : 'Research', blocked: n === 0 };
}

/** Refresh all theses: Build or Rebuild for every position that can take one now. */
export function batchThesesCopy(v: PositionsView) {
  const n = v.theses.count;
  const total = money(v.theses.total_usd);
  const parts: string[] = [];
  if (!n) parts.push(v.thesis_block || 'No position can take a thesis build now, so nothing is sent.');
  else {
    parts.push(total ? `${n} thesis build${n === 1 ? '' : 's'} cost ${total} together at recent sizes, from the Portfolio jobs budget.` : `${n} thesis build${n === 1 ? ' is' : 's are'} queued in your queue; recent builds are too few to size them.`);
    parts.push('A position with a thesis gets a proposed new version; the standing one stays until you accept it.');
    if (v.thesis_budget?.sentence) parts.push(v.thesis_budget.sentence);
  }
  const rows = v.positions.map((r) => ({ label: r.ticker, value: r.thesis.action ? (r.thesis.action === 'rebuild' ? `rebuild version ${r.thesis.version ?? 1}` : 'build the first') : shortWhy(r.thesis.why ?? 'nothing to build') }));
  return { title: n ? `Refresh ${n} thes${n === 1 ? 'is' : 'es'}?` : 'No thesis to build now', body: parts.join(' '), rows, confirm: n ? `Refresh ${n}` : 'Refresh', blocked: n === 0 };
}

/** A row's reason, short enough for a consequence row. */
export const shortWhy = (s: string) => {
  const t = s.replace(/\.$/, '');
  return t.length > 64 ? `${t.slice(0, 61).replace(/\s+\S*$/, '')}...` : t;
};

export const STATUS_WORD: Record<ReviewStatus, string> = { steady: 'Steady', watch: 'Worth a look', attention: 'Needs attention' };
export const STATUS_TONE: Record<ReviewStatus, 'ok' | 'warn' | 'danger'> = { steady: 'ok', watch: 'warn', attention: 'danger' };

/** The note's place: written, or where its job is. */
export function noteLine(it: ReviewItem): string {
  switch (it.note_state) {
    case 'written': return it.note ?? '';
    case 'queued': return 'The note is queued; it is written by the next cheap AI call.';
    case 'running': return 'The note is being written.';
    case 'failed': return `The note could not be written${it.note_why ? `: ${it.note_why}` : ''}.`;
  }
  return 'No note for this day.';
}

/** The settings card's estimate in one line, with the deep dives apart. */
export function estimateLines(s: ReviewSettings): string[] {
  const e = s.estimate;
  const out = [e.sentence];
  const dive = money(e.deep_dive_usd);
  if (s.knobs.daily_dives > 0) out.push(`Deep dives only when a position needs one: at most ${s.knobs.daily_dives} a day${dive ? `, ${dive} each` : ''}, from the Deep research budget.`);
  else out.push('Deep dives are off for the review: it only writes notes and ideas.');
  return out;
}
