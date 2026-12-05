/** AI sessions on /runs (revamp/research): one AI (or one code check) working on one part of the research. Grouped
 *  AI sessions first, then the safety checks run as code, collapsed: those call no AI, so steps, actions and cost are
 *  blank there and the group header says why once. Click opens the session. */
import type { Decl } from '../types';
import { errorWords, type RunRow } from '#lib/screens/research/query';

export const runs: Decl<RunRow> = {
  id: 'runs', rowHeight: 'double', rowKey: (r) => r.id, rowLabel: (r) => `${r.who} on ${r.subject}`,
  sort: { id: 'started_at', desc: true },
  group: {
    by: 'kind', order: ['ai', 'code'], collapsed: ['code'], summary: 'median', summarise: ['cost', 'steps'],
    labels: { ai: 'AI sessions', code: 'Safety checks, run as code' }, notes: { code: 'Code checks call no AI: no steps, actions or cost.' },
  },
  expand: 'navigate',
  actions: { visible: [{ label: 'Open', action: 'open' }] },
  presets: [{ label: 'All', filter: {} }, { label: 'Failed', filter: { status: 'failed' } }, { label: 'With claims', filter: {}, test: (r) => (r.claims ?? 0) > 0 }],
  search: { noun: 'sessions', placeholder: 'Find by asset, AI or error', text: (r) => `${r.subject} ${r.who} ${r.model} ${r.error ?? ''}` },
  columns: [
    { id: 'name', label: 'Session', kind: 'name', width: 'fill', min: 240, hand: true, sortable: true, accessor: (r) => (r.kind === 'code' ? r.subject : r.who), href: (r) => `/research/admin/runs/${r.id}`,
      sub: (r) => [r.kind === 'code' ? r.who : r.subject || null, errorWords(r.error) ?? `instructions ${r.prompt}`].filter(Boolean).join(' · '), definition: 'Which AI worked (or the asset, for code checks), on what, and how it ended.' },
    { id: 'status', label: 'Status', kind: 'lozenge', width: 112, hand: true, accessor: (r) => r.status, definition: 'Whether the session finished or failed.' },
    { id: 'steps', label: 'Steps', kind: 'num', width: 64, sortable: true, accessor: (r) => r.steps, definition: 'Back and forth turns the AI took.' },
    { id: 'actions_n', label: 'Actions', kind: 'num', width: 72, sortable: true, accessor: (r) => r.actions, definition: 'Things the AI did, such as opening a web page or running a search.' },
    { id: 'claims', label: 'Claims', kind: 'num', width: 72, sortable: true, hand: true, accessor: (r) => r.claims, definition: 'Sourced claims the session added to the evidence.' },
    { id: 'cost', label: 'Cost', kind: 'usd', width: 88, sortable: true, hand: true, card: 'figure', accessor: (r) => r.cost, definition: 'Our count of what this session\'s AI calls cost.' },
    { id: 'took', label: 'Took', kind: 'num', width: 80, accessor: (r) => r.took, definition: 'Time from start to finish.' },
    { id: 'started_at', label: 'Started', kind: 'time', width: 136, sortable: true, accessor: (r) => r.started_at, definition: 'When the session started, in UTC.' },
    { id: 'actions', label: 'Open', kind: 'actions', width: 72, accessor: () => null },
  ],
};
