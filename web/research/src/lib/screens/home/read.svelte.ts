/**
 * Read marks on the Needs you queue (headers skill: U toggles read and unread on the row under the cursor). A
 * decision is unread until you toggle it or open its case; the key includes when the decision was raised, so the
 * same coin raised again reads as new. Kept in this browser (localStorage mandate.read), trimmed to the newest 400.
 */
import { PersistedState } from 'runed';
import type { Decision } from '#lib/api';

const store = new PersistedState<string[]>('mandate.read', []);
const keyOf = (d: Decision) => `${d.kind}:${d.entity_id}:${d.at ?? ''}`;

export const readMarks = {
  isUnread: (d: Decision) => !store.current.includes(keyOf(d)),
  mark(d: Decision, read = true) {
    const k = keyOf(d);
    const has = store.current.includes(k);
    if (read && !has) store.current = [...store.current, k].slice(-400);
    else if (!read && has) store.current = store.current.filter((x) => x !== k);
  },
  toggle(d: Decision) { this.mark(d, this.isUnread(d)); },
};
