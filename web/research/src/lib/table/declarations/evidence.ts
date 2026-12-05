/** Claims on /evidence (revamp/research): every sourced claim the research found, grouped by asset (the four with the
 *  newest claims open), for or against, and how far the source can be trusted. Phone: stacked cards. */
import type { Decl } from '../types';
import type { ClaimRow } from '#lib/screens/research/query';

export const evidence: Decl<ClaimRow> = {
  id: 'evidence', rowHeight: 'double', rowKey: (r) => r.id, rowLabel: (r) => r.claim,
  sort: { id: 'created_at', desc: true },
  group: { by: 'asset', names: true, collapsed: [], collapseAfter: 4, last: ['Unknown asset'], summary: 'none' },
  expand: 'both',
  actions: { visible: [{ label: 'Source', action: 'source', when: (r: ClaimRow) => !!r.source_url }], overflow: [{ label: 'Open AI session', action: 'run' }] },
  presets: [{ label: 'All', filter: {} }, { label: 'Supporting', filter: { stance: 'for' } }, { label: 'Contradicting', filter: { stance: 'against' } }, { label: 'Direct data', filter: { reliability: 'primary' } }],
  search: { noun: 'claims', placeholder: 'Find a claim, asset or source', text: (r) => `${r.claim} ${r.asset} ${r.domain ?? ''} ${r.excerpt ?? ''}` },
  columns: [
    { id: 'name', label: 'Claim', kind: 'name', width: 'fill', min: 280, hand: true, accessor: (r) => r.claim, sub: (r) => r.domain ?? 'No source address kept', definition: 'What the research found, with its source.' },
    { id: 'stance', label: 'Supports', kind: 'lozenge', width: 112, hand: true, card: 'status', accessor: (r) => (r.stance === 'for' ? 'done' : 'failed'), word: (r) => (r.stance === 'for' ? 'Supporting' : 'Contradicting'), definition: 'Whether the claim supports the asset or contradicts it.' },
    { id: 'trust', label: 'Source', kind: 'text', width: 176, accessor: (r) => r.trust, definition: 'How much the score trusts the source; direct data counts most.' },
    { id: 'created_at', label: 'Found', kind: 'ago', width: 136, sortable: true, hand: true, accessor: (r) => r.created_at, definition: 'When the claim was recorded.' },
    { id: 'actions', label: 'Actions', kind: 'actions', width: 112, accessor: () => null },
  ],
};
