// Research in depth, requested by a signed-in wallet. The coin page and Your coins share this file and its words.
// GET /api/status says if Mandate starts research now (research_open, else research_line). It is public.
// Thus the page does not send a signed-out reader to sign in for a request that cannot start.
// GET /api/dives {left, of} gives the wallet's dives left today. Each answer also carries left and of.
// POST /api/coin/{q}/dive is the only way to start a dive.
import { api, ApiError } from '$lib/api';
import { resetWords } from '$lib/limits';
import { dd } from '$lib/desk';

export const DIVE = {
  go: 'Research it now',
  busy: 'Starting…',
  signIn: 'Sign in to research it',
  left: (left: number, of: number) => `${left} of ${of} left today`,
  /** The wallet used the day's research in depth. It says which limit, and the reset time in the reader's own time. */
  get none() { return `You've reached today's limit for deep dives. More at ${resetWords()}.`; },
  failed: 'Mandate could not take the request just now. Try again in a minute.'
};

/** Whether a new request for a coin's research in depth is possible: there is none, it stopped, or it is old.
 * Research stays fresh for three days. During that time the core answers 'fresh'. */
export function wantsDive(sec: { state?: string; at?: string | null } | null | undefined, now = Date.now()) {
  if (!sec || sec.state === 'none' || sec.state === 'stopped' || sec.state === 'failed') return true;
  return sec.state === 'ready' && !!sec.at && now - Date.parse(sec.at) > 3 * 864e5;
}

/** While research is fresh, the date of the next possible request: "Researched 6 Dec · Research again from 9 Dec".
 * Empty when a request is possible now, or while the research is in progress. */
export function diveAgainWords(sec: { state?: string; at?: string | null } | null | undefined, now = Date.now()): string {
  if (!sec || sec.state !== 'ready' || !sec.at || wantsDive(sec, now)) return '';
  const day = (iso: string) => dd(iso).replace(' ', '\u00a0'); // a day never breaks across lines
  return `Researched ${day(sec.at)} · Research again from ${day(new Date(Date.parse(sec.at) + 3 * 864e5).toISOString())}`;
}

export type DiveAnswer = { state: 'queued' | 'limit' | 'paused' | 'error' | string; line: string; left?: number | null; of?: number | null };

class Dives {
  open = $state(true);
  line = $state('');
  /** The dives left today for this wallet, and its daily allowance. Null until known. */
  left = $state<number | null>(null);
  of = $state<number | null>(null);
  private asked = false;
  private counted = false;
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
  /** Reads the allowance one time for a signed-in wallet. If the core does not give it, the count does not show. */
  count(force = false) {
    if (this.counted && !force) return;
    this.counted = true;
    api<{ left?: number; of?: number }>('/api/dives').then(
      (x) => this.take(x),
      () => {}
    );
  }
  /** The count's words, or '' while it is not known. */
  get leftWords() {
    return this.left != null && this.of ? DIVE.left(this.left, this.of) : '';
  }
  get spent() {
    return this.left === 0;
  }
  private take(x: { left?: number | null; of?: number | null } | null | undefined) {
    if (x?.left != null) this.left = x.left;
    if (x?.of != null) this.of = x.of;
  }
  /** Requests research in depth on one coin. A 401 returns state 'sign_in', so the caller can open sign-in. */
  async start(mint: string): Promise<DiveAnswer> {
    try {
      const x = await api<DiveAnswer>(`/api/coin/${encodeURIComponent(mint)}/dive`, { method: 'POST' });
      this.take(x);
      return { ...x, line: x?.line || 'Mandate took your request.' };
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) return { state: 'sign_in', line: e.sentence || '' };
      return { state: 'error', line: e instanceof ApiError && e.sentence ? e.sentence : DIVE.failed };
    }
  }
}
export const dives = new Dives();
