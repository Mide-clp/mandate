/**
 * Rows the operator decided in the last 5 s. A refetch that left the server before the decision committed would
 * bring the row back for one render and make it blink; the queue filters these out until the server agrees.
 * `version` is rune state: the queue's query options read it, so every change gives TanStack a new `select`
 * and the filter re-runs even when the server's data is structurally unchanged (select is memoised on data).
 */
import type { Decision, NeedsYou } from '#lib/api';

const WINDOW_MS = 5000;
const keyOf = (r: Pick<Decision, 'kind' | 'entity_id'>) => `${r.kind}:${r.entity_id}`;

class Decided {
  version = $state(0);
  private at = new Map<string, number>();
  mark(r: Decision) { this.at.set(keyOf(r), Date.now()); this.version++; }
  /** Undo, or a failed request: the row may come back. */
  forget(r: Decision) { if (this.at.delete(keyOf(r))) this.version++; }
  filter(d: NeedsYou): NeedsYou {
    const now = Date.now();
    for (const [k, t] of this.at) if (now - t > WINDOW_MS) this.at.delete(k);
    return this.at.size ? { ...d, rows: d.rows.filter((r) => !this.at.has(keyOf(r))) } : d;
  }
}
export const decided = new Decided();
