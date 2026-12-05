/**
 * This browser's sign-in (core package authz). The core keeps a 7 day session behind an HttpOnly cookie that page
 * scripts never see; this store only knows what GET /api/session says: signed in or not, and until when. Writes ask
 * for a sign-in through `requestSignIn`, which opens the one SignInDialog (mounted in the layout) and resolves true
 * once signed in, false when the user chose Not now. Concurrent writes share one dialog.
 */
import { ApiError } from './error';

export type SessionState = { signed_in: boolean; expires_at?: string; created_at?: string; writes_enabled: boolean; asks_today?: number; asks_limit?: number };

class Session {
  /** False until GET /api/session has answered once. */
  known = $state(false);
  signedIn = $state(false);
  expiresAt = $state<string | null>(null);
  writesEnabled = $state(true);
  /** Questions the signed-in wallet has asked today, and how many a day it may ask (absent when signed out). */
  asksToday = $state<number | null>(null);
  asksLimit = $state<number | null>(null);
  /** The dialog is asking (SignInDialog reads this). */
  asking = $state(false);
  private waiters: ((ok: boolean) => void)[] = [];
  private loading: Promise<void> | null = null;

  apply(s: SessionState) {
    this.known = true;
    this.signedIn = s.signed_in;
    this.expiresAt = s.signed_in ? (s.expires_at ?? null) : null;
    this.writesEnabled = s.writes_enabled;
    this.asksToday = s.asks_today ?? null;
    this.asksLimit = s.asks_limit ?? null;
  }

  /** Reads GET /api/session; a failure leaves the state unknown (a write then simply tries, and a 401 asks). */
  refresh(): Promise<void> {
    this.loading ??= fetch('/api/research/session', { credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(async (r) => { if (r.ok) this.apply((await r.json()) as SessionState); })
      .catch(() => undefined)
      .finally(() => { this.loading = null; });
    return this.loading;
  }

  /** Called on a 401 from a write: the cookie is gone or expired. */
  lost() { this.known = true; this.signedIn = false; this.expiresAt = null; }

  /** POST /api/session; throws ApiError with the core's sentence on a wrong token (401) or too many tries (429). */
  async signIn(token: string): Promise<void> {
    const r = await fetch('/api/research/session', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token }) });
    if (!r.ok) {
      let msg = r.statusText;
      try { msg = (await r.json()).error ?? msg; } catch { /* keep */ }
      throw new ApiError(r.status, msg);
    }
    this.apply((await r.json()) as SessionState);
  }

  /** DELETE /api/session: forgets this browser's sign-in on the core and clears the cookie. */
  async signOut(): Promise<void> {
    const r = await fetch('/api/research/session', { method: 'DELETE', credentials: 'same-origin' });
    if (!r.ok) { let msg = r.statusText; try { msg = (await r.json()).error ?? msg; } catch { /* keep */ } throw new ApiError(r.status, msg); }
    this.apply((await r.json()) as SessionState);
  }

  /** Opens the sign-in dialog (once, however many writes are waiting) and resolves with whether it succeeded. */
  requestSignIn(): Promise<boolean> {
    // Mandate signs people in with their wallet on the front pages; a write that needs it sends them there.
    if (typeof location !== 'undefined') location.href = '/?signin=1';
    return Promise.resolve(false);
  }

  /** The dialog's answer: every waiting write resumes (true) or gives up (false). */
  settle(ok: boolean) {
    this.asking = false;
    const w = this.waiters; this.waiters = [];
    for (const f of w) f(ok);
  }
}

export const session = new Session();

/** "Sat 18 Oct, 09:00" in the user's own time zone. */
export function untilText(iso: string | null): string {
  if (!iso) return 'not known';
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return 'not known';
  const day = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short' }).format(t);
  const time = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false }).format(t);
  return `${day}, ${time}`;
}
