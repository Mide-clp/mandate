// Whether Mandate writes new notes now (GET /api/status: notes_open, and notes_line when it does not).
// The page asks one time for each visit. Until the answer comes, the pages keep their own line.
import { api } from '$lib/api';

class Notes {
  open = $state(true);
  line = $state('');
  private asked = false;
  ask() {
    if (this.asked) return;
    this.asked = true;
    api<{ notes_open?: boolean; notes_line?: string }>('/api/status').then(
      (s) => {
        this.open = s.notes_open !== false;
        this.line = s.notes_line ?? '';
      },
      () => (this.asked = false)
    );
  }
  /** The core's sentence while no note can start. Empty when notes are open. */
  get closed(): string {
    return this.open ? '' : this.line || 'Mandate is not writing new notes right now. The notes already written stay as they are.';
  }
}
export const notes = new Notes();
