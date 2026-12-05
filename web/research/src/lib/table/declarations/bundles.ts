/** Deep dives on /deep-dives (revamp/research): one full research pass per row, grouped in progress, finished, failed.
 *  The name over the plain failure reason or what came of it; cost, budget and how long it took right-aligned in
 *  mono. A failed deep dive with no recorded cost says so with the missing glyph. Click opens the deep dive. */
import type { Decl } from '../types';
import { bundleWhy, type BundleRow } from '#lib/screens/research/query';

const STATUS: Record<string, string> = { failed: 'failed', done: 'done', running: 'running', waiting: 'waiting', queued: 'queued', cancelled: 'cancelled' };
const group = (r: BundleRow) => (['running', 'waiting', 'queued'].includes(r.status) ? 'active' : r.status === 'done' ? 'done' : 'failed');
export const bundles: Decl<BundleRow> = {
  id: 'bundles', rowHeight: 'double', rowKey: (r) => r.id, rowLabel: (r) => `Deep dive on ${r.subject}`,
  sort: { id: 'started_at', desc: true },
  group: { by: group, order: ['active', 'done', 'failed'], collapsed: [], summary: 'median', summarise: ['cost'], labels: { active: 'In progress', done: 'Finished', failed: 'Failed' } },
  expand: 'navigate',
  actions: { visible: [{ label: 'Open', action: 'open' }], overflow: [{ label: 'Open asset', action: 'subject', when: (r: BundleRow) => !!r.subject_id }] },
  presets: [{ label: 'All', filter: {} }, { label: 'Failed', filter: {}, test: (r) => r.status === 'failed' }, { label: 'With a report', filter: {}, test: (r) => !!r.report_id }],
  search: { noun: 'deep dives', placeholder: 'Find a deep dive by asset or reason', text: (r) => `${r.subject} ${r.error ?? ''} ${r.status}` },
  columns: [
    { id: 'name', label: 'Deep dive', kind: 'name', width: 'fill', min: 240, hand: true, sortable: true, accessor: (r) => r.subject, href: (r) => `/research/deep-dives/${r.id}`,
      sub: (r) => bundleWhy(r.error) ?? (r.report_id ? 'Report written.' : r.status === 'waiting' ? 'Waiting for your decision before it continues.' : 'No report yet.'), definition: 'The asset researched, with what came of the deep dive.' },
    { id: 'status', label: 'Status', kind: 'lozenge', width: 136, hand: true, accessor: (r) => STATUS[r.status] ?? 'info', definition: 'Whether the deep dive is running, waiting on you, finished or failed.' },
    { id: 'runs', label: 'AI sessions', kind: 'num', width: 88, sortable: true, hand: true, accessor: (r) => r.runs, definition: 'How many AIs worked on this deep dive (researchers, devil\'s advocate, final review).' },
    { id: 'cost', label: 'Cost', kind: 'usd', width: 88, sortable: true, hand: true, card: 'figure', accessor: (r) => r.cost, definition: 'Our count of what the AI calls in this deep dive cost.', absent: { missing: 'Cost was not recorded for this deep dive.' } },
    { id: 'budget', label: 'Budget', kind: 'usd', width: 80, sortable: true, accessor: (r) => r.budget, definition: 'The most this deep dive was allowed to spend.' },
    { id: 'took', label: 'Took', kind: 'num', width: 88, accessor: (r) => r.took, definition: 'Time from start to finish.' },
    { id: 'started_at', label: 'Started', kind: 'time', width: 136, sortable: true, accessor: (r) => r.started_at, definition: 'When the deep dive started, in UTC.' },
    { id: 'actions', label: 'Actions', kind: 'actions', width: 104, accessor: () => null },
  ],
};
