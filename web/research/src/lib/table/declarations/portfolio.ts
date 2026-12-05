/** Every change on /portfolio (tables skill): one row per line of the book's position log, newest first. The log is
 *  append only; a row opens its position's file, where its note is written and it can be undone. Hand columns
 *  (asset, value; fill + 104 = 358 at 390). */
import type { Decl } from '../types';

export type LogRow = { key: string; id: number; subject: string; ticker: string; when: string; day: string; change: string; delta: number; value: number; signed: string; note: string; locked: boolean };

export const changes: Decl<LogRow> = {
  id: 'portfolio-log', rowHeight: 'data', rowKey: (r) => r.key, rowLabel: (r) => `${r.ticker} ${r.change}, ${r.day}`,
  sort: { id: 'when', desc: true },
  unitLine: 'Paper trades only. Days are UTC. Open a row to write its note or undo it.',
  search: { noun: 'changes', placeholder: 'Find a ticker or a note', text: (r) => `${r.ticker} ${r.note}` },
  expand: 'inspector',
  actions: { visible: [{ label: 'Open', action: 'open', primary: true }], overflow: [{ label: 'Undo', action: 'undo', destructive: true, when: (r: LogRow) => !r.locked }] },
  columns: [
    { id: 'when', label: 'Day (UTC)', kind: 'date', width: 104, sortable: true, accessor: (r) => r.when },
    { id: 'asset', label: 'Asset', kind: 'name', width: 'fill', min: 200, hand: true, handWidth: 'fill', card: 'title', sortable: true, accessor: (r) => r.ticker, sub: (r) => r.note || null },
    { id: 'change', label: 'Change', kind: 'text', width: 200, hand: true, card: 'meta', definition: 'How many were bought (plus) or sold (minus), and the price each.', accessor: (r) => r.change },
    { id: 'value', label: 'Value', kind: 'text', width: 104, hand: true, card: 'figure', definition: 'The change times its price, in dollars.', accessor: (r) => r.signed },
  ],
};
