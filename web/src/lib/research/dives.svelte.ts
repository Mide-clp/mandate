// Whether Mandate is starting new research in depth right now (GET /api/status: research_open, and research_line
// when it is not). A public read, so a signed-out reader is not sent to sign in for a request that cannot start.
// Asked once a visit; until it answers, the page offers the way to ask.
import { api } from '$lib/api';

class Dives {
  open = $state(true);
  line = $state('');
  private asked = false;
  ask() {
    if (this.asked) return;
    this.asked = true;
    api<{ research_open?: boolean; research_line?: string }>('/api/status').then(
      (s) => {
        this.open = s.research_open !== false;
        this.line = s.research_line || 'Mandate is not starting new research right now.';
      },
      () => (this.asked = false)
    );
  }
}
export const dives = new Dives();
