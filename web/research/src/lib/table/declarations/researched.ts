/** Researched assets on /research (tables skill; revamp/research): every asset grouped by stage, research done first, new finds
 *  and the closed stages collapsed, so 80 unscored new finds never bury the handful that were researched. 48 px rows
 *  (name over the research summary). A group whose rows have no evidence score yet says so once in its header.
 *  Phone: stacked cards (name, summary, stage, score). */
import type { Decl } from '../types';
import { assetLine, firstSentence, type SubjectRow } from '#lib/screens/research/query';

export type { SubjectRow as ResearchedRow } from '#lib/screens/research/query';
const OPEN = ['candidate', 'scouted', 'researched'];
const LIVE = ['candidate', 'scouted', 'researched', 'watchlist', 'promoted'];

export const researched: Decl<SubjectRow> = {
  id: 'researched', rowHeight: 'double', rowKey: (r) => r.id, rowLabel: (r) => r.name,
  sort: { id: 'score', desc: true },
  group: {
    by: 'stage', order: ['researched', 'position', 'scouted', 'promoted', 'watchlist', 'candidate'], last: ['exited', 'dropped', 'vetoed'],
    collapsed: ['candidate', 'exited', 'dropped', 'vetoed'], summary: 'median', summarise: ['score'],
    notes: (key, rows) => {
      if (key === 'candidate') return 'Not screened or researched yet, so no evidence strength.';
      if (rows.every((r) => r.score === null)) return key === 'watchlist' ? 'Added to the watchlist before any research ran: no evidence strength yet.' : 'No evidence strength yet.';
      return undefined;
    },
  },
  select: { batch: [{ label: 'Add to watchlist', action: 'watch' }, { label: 'Reject', action: 'reject', destructive: true }] },
  expand: 'both',
  actions: {
    visible: [{ label: 'Add to watchlist', action: 'watch', primary: true, when: (r: SubjectRow) => OPEN.includes(r.stage) }, { label: 'Reject', action: 'reject', destructive: true, when: (r: SubjectRow) => LIVE.includes(r.stage) }],
    overflow: [{ label: 'Open asset', action: 'open' }, { label: 'Open source page', action: 'source', when: (r: SubjectRow) => !!r.url }],
  },
  search: { noun: 'assets', placeholder: 'Find an asset, chain or ticker', text: (r) => `${r.name} ${r.identifier ?? ''} ${r.chain ?? ''} ${r.kind}` },
  columns: [
    { id: 'select', label: 'Select', kind: 'select', width: 32, accessor: () => null },
    { id: 'name', label: 'Asset', kind: 'name', width: 'fill', min: 240, hand: true, sortable: true, accessor: (r) => r.name,
      sub: (r) => firstSentence(r.summary) ?? assetLine(r), href: (r) => `/research/assets/${r.id}`, definition: 'The asset, with the first line of its latest research report.' },
    { id: 'stage', label: 'Stage', kind: 'lozenge', width: 144, hand: true, card: 'status', desk: false, accessor: (r) => r.stage, definition: 'Where the asset is: idea, screened, researched, watchlist, ready to buy, open position (paper) or closed.' },
    { id: 'score', label: 'Evidence strength', kind: 'score', width: 128, hand: true, sortable: true, accessor: (r) => r.score,
      definition: 'How much solid, sourced evidence the research found, out of 100. It scores the evidence, not the asset.', absent: { notYet: 'Shown after research.' } },
    { id: 'chance', label: 'Confidence', kind: 'chance', width: 120, card: 'meta', sortable: true, accessor: (r) => r.chance,
      definition: 'How likely the research thinks its call is to come true: low under 45%, medium 45 to 69%, high 70% and up.', absent: { notYet: 'Appears after research.' } },
    { id: 'reports', label: 'Reports', kind: 'num', width: 72, sortable: true, accessor: (r) => r.reports, definition: 'Research reports written about this asset.', absent: { notYet: 'No report yet.' } },
    { id: 'rated_at', label: 'Rated', kind: 'ago', width: 136, card: 'meta', sortable: true, accessor: (r) => r.rated_at, definition: 'When the latest research report was written.', absent: { notYet: 'Not rated yet.' } },
    { id: 'updated_at', label: 'Last change', kind: 'ago', width: 136, sortable: true, accessor: (r) => r.updated_at, definition: 'When anything about this asset last changed.' },
    { id: 'actions', label: 'Actions', kind: 'actions', width: 168, accessor: () => null },
  ],
};
