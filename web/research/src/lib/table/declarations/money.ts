/** AI sessions on /money (tables skill): one row per AI session from the ledger (group_by day, run, kind, provider,
 *  model, subject), newest day first then the costliest. Hand columns (job, cost; fill + 96 = 358 at 390). */
import type { Decl } from '../types';

export type SessionRow = { key: string; day: string; job: string; asset: string; model: string; service: string; calls: number; tokens: string; cost: string; unpriced: number };

export const sessions: Decl<SessionRow> = {
  id: 'money-sessions', rowHeight: 'data', rowKey: (r) => r.key, rowLabel: (r) => `${r.job} on ${r.asset}, ${r.day}`,
  sort: { id: 'day', desc: true },
  unitLine: 'Days are UTC days, the AI companies\' billing day. Hover a cost for the exact figure.',
  columns: [
    { id: 'day', label: 'Day (UTC)', kind: 'date', width: 104, sortable: true, accessor: (r) => r.day },
    { id: 'job', label: 'Job', kind: 'text', width: 'fill', min: 160, hand: true, handWidth: 'fill', sortable: true, accessor: (r) => r.job },
    { id: 'asset', label: 'Asset', kind: 'text', width: 'fill', min: 144, sortable: true, accessor: (r) => r.asset },
    { id: 'model', label: 'AI', kind: 'text', width: 152, sortable: true, accessor: (r) => r.model },
    { id: 'calls', label: 'Calls', kind: 'num', width: 64, sortable: true, accessor: (r) => r.calls },
    { id: 'tokens', label: 'Tokens', kind: 'text', width: 200, definition: 'Pieces of text the AI reads and writes; you pay per token. Cache reads are cheaper repeats.', accessor: (r) => r.tokens },
    { id: 'cost', label: 'Cost', kind: 'usd', width: 96, hand: true, sortable: true, definition: 'Our count: every call priced when it happened.', accessor: (r) => r.cost },
  ],
};
