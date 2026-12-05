/** Shared component contracts (stack skill). */
import type { DigestNote, NoteRow as ApiNoteRow } from '#lib/api';

export type Action = { label: string; onclick: () => void; variant?: 'primary' | 'secondary'; pending?: boolean; pendingLabel?: string; unavailable?: string };

/** One ranked digest sentence as GET /api/digest returns it. */
export type NoteRow = ApiNoteRow;
/** The desk note, exactly as GET /api/digest returns it (narration skill: label, headline, quiet, sentences, footer, mark, link). */
export type Note = DigestNote;
