/** Ideas on /ideas (revamp/research): what the data sources listed and how each did on the safety checks.
 *  Grouped: picked for a deep dive, screened, passed checks (waiting for a quick screen), failed checks (collapsed).
 *  Protocol figures (money locked, its 7 day change) and token figures (boosts) each say n/a for the other kind once,
 *  in the column tip. Phone: stacked cards. */
import type { Decl } from '../types';
import { kindWord, feedWord, type CandidateRow } from '#lib/screens/research/query';

const WORD: Record<string, string> = { gating: 'Checking', dropped: 'Failed checks', gated: 'Passed checks', scouted: 'Screened', picked: 'Picked', awaiting_signoff: 'Awaiting approval', signoff_rejected: 'Passed' };
const STATUS: Record<string, string> = { gating: 'running', dropped: 'dropped', gated: 'passed', scouted: 'scouted', picked: 'picked', awaiting_signoff: 'waiting', signoff_rejected: 'vetoed' };
export const candidates: Decl<CandidateRow> = {
  id: 'candidates', rowHeight: 'double', rowKey: (r) => r.id, rowLabel: (r) => r.name,
  sort: { id: 'last_seen', desc: true },
  group: {
    by: 'status', order: ['gating', 'awaiting_signoff', 'picked', 'scouted', 'gated', 'signoff_rejected', 'dropped'], collapsed: ['dropped'], summary: 'median', summarise: ['tvl'],
    labels: { gating: 'Being checked now', awaiting_signoff: 'Waiting for research approval', signoff_rejected: 'Passed (your call)', picked: 'Picked for a deep dive', scouted: 'Screened', gated: 'Passed safety checks', dropped: 'Failed safety checks' },
    notes: { gated: 'Waiting for its initial screen.', dropped: 'Failed at least one check. Re-check if the numbers changed.' },
  },
  select: { batch: [{ label: 'Re-check', action: 'recheck' }] },
  expand: 'both',
  actions: {
    visible: [{ label: 'Deep dive', action: 'dive', primary: true, when: (r: CandidateRow) => r.status !== 'dropped' }, { label: 'Re-check', action: 'recheck', when: (r: CandidateRow) => r.status === 'dropped' }],
    overflow: [{ label: 'Open asset', action: 'open', when: (r: CandidateRow) => !!r.subject_id }, { label: 'Open source page', action: 'source', when: (r: CandidateRow) => !!r.url }],
  },
  presets: [{ label: 'All', filter: {} }, { label: 'Protocols', filter: { kind: 'protocol' } }, { label: 'Tokens', filter: { kind: 'token' } }, { label: 'Coins', filter: { kind: 'coin' } }],
  search: { noun: 'ideas', placeholder: 'Find an idea, chain or source', text: (r) => `${r.name} ${r.identifier} ${r.chain ?? ''} ${r.feed} ${r.symbol ?? ''}` },
  columns: [
    { id: 'select', label: 'Select', kind: 'select', width: 32, accessor: () => null },
    { id: 'name', label: 'Idea', kind: 'name', width: 'fill', min: 220, hand: true, sortable: true, accessor: (r) => r.name,
      sub: (r) => [kindWord(r.kind), r.chain, `from ${feedWord(r.feed)}`].filter(Boolean).join(' · '), definition: 'What was listed, its kind and chain, and which data source listed it.' },
    { id: 'status', label: 'Safety checks', kind: 'lozenge', width: 136, hand: true, card: 'status', desk: false, accessor: (r) => STATUS[r.status] ?? r.status, word: (r) => WORD[r.status], definition: 'Automatic checks every idea must pass, such as enough liquidity and age.' },
    { id: 'tvl', label: 'TVL', kind: 'big-usd', width: 104, sortable: true, card: 'figure', accessor: (r) => r.tvl, definition: 'Total value locked in the protocol (TVL), from DefiLlama. n/a for tokens.', absent: { na: 'n/a for tokens.' } },
    { id: 'tvl7d', label: '7 day change', kind: 'pct', width: 96, sortable: true, hand: true, accessor: (r) => r.tvl7d, definition: 'Change in TVL over the last 7 days. n/a for tokens.' },
    { id: 'boost', label: 'Boosts', kind: 'num', width: 72, sortable: true, hand: true, accessor: (r) => r.boost, definition: 'Paid promotion bought for the token on DexScreener. n/a for protocols.' },
    { id: 'seen', label: 'Listed', kind: 'num', width: 64, sortable: true, accessor: (r) => r.seen, definition: 'How many times the data sources listed it.' },
    { id: 'last_seen', label: 'Last listed', kind: 'ago', width: 136, sortable: true, hand: true, accessor: (r) => r.last_seen, definition: 'When a data source last listed it.' },
    { id: 'actions', label: 'Actions', kind: 'actions', width: 136, accessor: () => null },
  ],
};
