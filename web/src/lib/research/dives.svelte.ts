// Research in depth, asked for by a signed-in wallet: whether Mandate is starting any right now (GET /api/status:
// research_open, and research_line when it is not; public, so a signed-out reader is not sent to sign in for a request
// that cannot start), how many this wallet has left today (GET /api/dives {left, of}, and left/of on each answer), and
// the one way to start one (POST /api/coin/{q}/dive). Shared by the coin page and Your coins; the words are here too,
// so every place says the same.
import { api, ApiError } from '$lib/api';
import { resetWords } from '$lib/limits';
import { dd } from '$lib/desk';

export const DIVE = {
  go: 'Research it now',
  busy: 'Starting…',
  signIn: 'Sign in to research it',
  left: (left: number, of: number) => `${left} of ${of} left today`,
  /** The day's research in depth is used: which limit, and only when it starts again, in the reader's own time. */
  get none() { return `You've reached today's limit for research in depth. More at ${resetWords()}.`; },
  failed: 'Mandate could not take the request just now. Try again in a minute.'
};

/** Whether a coin's research in depth can be asked for again: there is none, it stopped, or it is older than the three
 * days Mandate keeps research fresh (core answers 'fresh' inside them). */
export function wantsDive(sec: { state?: string; at?: string | null } | null | undefined, now = Date.now()) {
  if (!sec || sec.state === 'none' || sec.state === 'stopped' || sec.state === 'failed') return true;
  return sec.state === 'ready' && !!sec.at && now - Date.parse(sec.at) > 3 * 864e5;
}

/** While research is fresh, when it can be asked for again: "Researched 6 Dec · Research again from 9 Dec". Empty when
 * it can be asked for now, or while it is being gathered. The same words on the coin page and on Your coins. */
export function diveAgainWords(sec: { state?: string; at?: string | null } | null | undefined, now = Date.now()): string {
  if (!sec || sec.state !== 'ready' || !sec.at || wantsDive(sec, now)) return '';
  const day = (iso: string) => dd(iso).replace(' ', '\u00a0'); // a day never breaks across lines
  return `Researched ${day(sec.at)} · Research again from ${day(new Date(Date.parse(sec.at) + 3 * 864e5).toISOString())}`;
}

export type DiveAnswer = { state: 'queued' | 'limit' | 'paused' | 'error' | string; line: string; left?: number | null; of?: number | null };

class Dives {
  open = $state(true);
  line = $state('');
  /** Research this wallet may still ask for today, and its daily allowance; null until known. */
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
  /** Reads the allowance once for a signed-in wallet. A Mandate that does not serve it yet leaves the count out. */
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
  /** Asks for research in depth on one coin. A 401 comes back as state 'sign_in' so the caller can open sign-in. */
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
