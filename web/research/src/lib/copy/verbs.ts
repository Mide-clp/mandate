/**
 * The Needs you verbs (component-plain-language, operator decision 11 Oct 2026). The server sends the label; the
 * console acts on the intent, so a wording change never touches behaviour. Keys follow the intent: 1 accepts,
 * 2 rejects, 3 (or H) puts off, whatever the row's kind.
 */
export type Intent = 'accept' | 'reject' | 'later' | 'release' | 'raise';

export function intentOf(label: string): Intent | null {
  if (label === 'Watch') return 'accept';
  if (label === 'Reject') return 'reject';
  if (label === 'Not now') return 'later';
  if (label === 'Use it now') return 'release';
  if (label.startsWith('Raise to')) return 'raise';
  return null;
}

/** Shortcut key printed beside the verb on the cursor row. */
export const keyOf: Record<Intent, string> = { accept: '1', release: '1', raise: '1', reject: '2', later: '3' };

/** Label while the verb is in flight (after the 300 ms gate). */
export const pendingOf: Record<Intent, string> = { accept: 'Watching...', reject: 'Rejecting...', later: 'Not now', release: 'Starting...', raise: 'Raising...' };

/** Rejecting drops the subject: destructive text on paper. */
export const destructive = (i: Intent | null) => i === 'reject';

/** The verb's quick tip: what pressing it does to this row, never just the verb again (tooltips skill). */
export const tipOf = (verb: string, name: string): string => {
  switch (intentOf(verb)) {
    case 'accept': return `Watch ${name}: it moves to Watching and keeps its report`;
    case 'reject': return `Reject ${name}: it drops out of research`;
    case 'later': return `Not now: ${name} comes back to the queue later`;
    case 'release': return `Let ${name} take jobs again now`;
    case 'raise': return 'Raise today\'s budget so waiting jobs can run';
    default: return `${verb} ${name}`;
  }
};
/** Every key a verb answers to (Later also takes H), for the keycaps in its tip. */
export const keysOf = (verb: string): string => {
  const it = intentOf(verb);
  return it ? (it === 'later' ? '3' : keyOf[it]) : '';
};
