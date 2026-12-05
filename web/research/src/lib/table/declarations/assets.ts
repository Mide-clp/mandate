/** All assets on /assets (revamp/research): the index, grouped by kind (coins, protocols, stocks, tokens, others),
 *  filtered by stage. 40 px rows; the name over its kind, chain and identifier. Phone: stacked cards. */
import type { Decl } from '../types';
import { assetLine, type SubjectRow } from '#lib/screens/research/query';

const MAIN = ['protocol', 'coin', 'stock', 'token'];
export const assets: Decl<SubjectRow> = {
  id: 'assets', rowHeight: 'double', rowKey: (r) => r.id, rowLabel: (r) => r.name,
  sort: { id: 'updated_at', desc: true },
  group: {
    by: (r) => (MAIN.includes(r.kind) ? r.kind : 'other'), order: ['coin', 'token', 'protocol', 'stock'], last: ['other'], collapsed: [], collapseAfter: 2,
    summary: 'none', labels: { coin: 'Coins', token: 'Tokens', protocol: 'Protocols', stock: 'Stocks', other: 'Currencies, cash and tests' },
    notes: (_k, rows) => (rows.every((r) => r.score === null) ? 'None researched yet, so no evidence strength.' : undefined),
  },
  select: { batch: [{ label: 'Add to watchlist', action: 'watch' }, { label: 'Reject', action: 'reject', destructive: true }] },
  expand: 'navigate',
  actions: { visible: [{ label: 'Open', action: 'open' }], overflow: [{ label: 'Add to watchlist', action: 'watch', when: (r: SubjectRow) => ['candidate', 'scouted', 'researched'].includes(r.stage) }, { label: 'Open source page', action: 'source', when: (r: SubjectRow) => !!r.url }] },
  presets: [
    { label: 'All', filter: {} },
    { label: 'Researched', filter: {}, test: (r) => r.score !== null },
    { label: 'Watchlist', filter: { stage: 'watchlist' } },
    { label: 'Open positions', filter: {}, test: (r) => r.stage === 'position' || r.stage === 'promoted' },
    { label: 'Ideas', filter: {}, test: (r) => r.stage === 'candidate' || r.stage === 'scouted' },
  ],
  search: { noun: 'assets', placeholder: 'Find an asset, chain or identifier', text: (r) => `${r.name} ${r.identifier ?? ''} ${r.chain ?? ''} ${r.kind}` },
  columns: [
    { id: 'select', label: 'Select', kind: 'select', width: 32, accessor: () => null },
    { id: 'name', label: 'Asset', kind: 'name', width: 'fill', min: 240, hand: true, sortable: true, accessor: (r) => r.name, sub: (r) => [assetLine(r), r.value_word ?? null].filter(Boolean).join(' · '), href: (r) => `/research/assets/${r.id}`, definition: 'The asset, its kind, chain and identifier.' },
    { id: 'stage', label: 'Stage', kind: 'lozenge', width: 144, hand: true, accessor: (r) => r.stage, definition: 'Where the asset is: idea, screened, researched, watchlist, ready to buy, open position (paper) or closed.' },
    { id: 'score', label: 'Evidence strength', kind: 'score', width: 128, hand: true, sortable: true, accessor: (r) => r.score, definition: 'How much solid, sourced evidence the research found, out of 100. It scores the evidence, not the asset.', absent: { notYet: 'Shown after research.' } },
    { id: 'reports', label: 'Reports', kind: 'num', width: 72, sortable: true, accessor: (r) => r.reports, definition: 'Research reports written about this asset.', absent: { notYet: 'No report yet.' } },
    { id: 'created_at', label: 'Added', kind: 'ago', width: 136, sortable: true, accessor: (r) => r.created_at, definition: 'When the desk started tracking it.' },
    { id: 'updated_at', label: 'Last change', kind: 'ago', width: 136, sortable: true, hand: true, accessor: (r) => r.updated_at, definition: 'When anything about this asset last changed.' },
    { id: 'actions', label: 'Actions', kind: 'actions', width: 104, accessor: () => null },
  ],
};
