/** Notification words (component-plain-language): the three severities and the bell's names. The rows' sentences are
 *  the core's; nothing here composes them. */
import type { Note, NoteCount, Severity } from './api';

export const SEVERITY_WORD: Record<Severity, string> = { needs_you: 'Action items', worth_knowing: 'Worth knowing', fyi: 'FYI' };
export const SEVERITIES: Severity[] = ['needs_you', 'worth_knowing', 'fyi'];

/** The bell's accessible name: the whole phrase with its noun, never a bare number (count badge skill). */
export function bellLabel(c: NoteCount | undefined): string {
  if (!c) return 'Notifications';
  if (!c.unread) return 'Notifications, nothing unread';
  const parts: string[] = [];
  if (c.needs_you) parts.push(`${c.needs_you} ${c.needs_you === 1 ? 'needs' : 'need'} you`);
  if (c.worth_knowing) parts.push(`${c.worth_knowing} worth knowing`);
  return `Notifications, ${parts.join(' and ')}`;
}

/** The pill's text: the numeral, 9+ past nine. */
export const pill = (n: number) => (n > 9 ? '9+' : String(n));

export const isUnread = (n: Note) => !n.read_at && !n.acted_at && !n.resolved_at;
export const isClosed = (n: Note) => !!n.acted_at || !!n.resolved_at;

/** A row's state in one word for its meta line. */
export function stateWord(n: Note): string {
  if (n.acted_at) return 'Done';
  if (n.resolved_at) return 'Cleared';
  if (!n.read_at) return 'Unread';
  return 'Read';
}

/** A grouped row's count in words: "12 times", or "" for a single one. */
export const timesWord = (n: Note) => (n.count > 1 ? `${n.count} times` : '');

/** The newest few entries a group kept (payload.recent), newest first. */
export function recentOf(n: Note): { at: string | null; text: string }[] {
  const r = n.payload?.recent;
  if (!Array.isArray(r)) return [];
  return r.filter((x): x is { at: string | null; text: string } => !!x && typeof x === 'object' && typeof (x as { text?: unknown }).text === 'string');
}
