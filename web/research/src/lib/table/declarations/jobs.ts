/** Jobs on /live (tables skill): 40 px rows, presets, batch Cancel and Re-run, Enter opens the bundle.
 *  Hand columns (status, subject, cost; 136 + fill + 96 = 358 at 390): the operator's brief asks for a phone Jobs list. */
import type { Decl } from '../types';

export type JobRow = { id: string; status: 'queued' | 'running' | 'done' | 'failed' | 'cancelled' | 'waiting'; type: string; subject: string; queued_at: string; started_at: string | null; duration: string | null; cost: string | null; provider: string | null };

export const jobs: Decl<JobRow> = {
  id: 'jobs', rowHeight: 'action', rowKey: (r) => r.id, rowLabel: (r) => `${r.type} on ${r.subject}`,
  sort: { id: 'queued_at', desc: true },
  select: { batch: [{ label: 'Cancel', action: 'cancel' }, { label: 'Re-run', action: 'rerun' }] },
  expand: 'navigate',
  actions: { visible: [{ label: 'Cancel', action: 'cancel' }, { label: 'Re-run', action: 'rerun' }], overflow: [{ label: 'Open deep dive', action: 'open' }] },
  presets: [{ label: 'All', filter: {} }, { label: 'Recent errors (15 min)', filter: { status: 'failed' } }],
  columns: [
    { id: 'select', label: 'Select', kind: 'select', width: 32, accessor: () => null },
    { id: 'status', label: 'Status', kind: 'lozenge', width: 136, hand: true, accessor: (r) => r.status },
    { id: 'type', label: 'Type', kind: 'text', width: 96, accessor: (r) => r.type },
    { id: 'subject', label: 'Asset', kind: 'text', width: 'fill', min: 144, hand: true, sortable: true, accessor: (r) => r.subject },
    { id: 'queued_at', label: 'Queued', kind: 'time', width: 136, sortable: true, accessor: (r) => r.queued_at },
    { id: 'started_at', label: 'Started', kind: 'time', width: 136, accessor: (r) => r.started_at },
    { id: 'duration', label: 'Duration', kind: 'num', width: 96, accessor: (r) => r.duration },
    { id: 'cost', label: 'Cost so far', kind: 'usd', width: 96, hand: true, sortable: true, definition: 'Our count: every AI call this job made, priced when it ran', accessor: (r) => r.cost },
    { id: 'provider', label: 'Provider', kind: 'text', width: 96, accessor: (r) => r.provider },
    { id: 'actions', label: 'Actions', kind: 'actions', width: 176, accessor: () => null },
  ],
};
