/**
 * Who is looking, as Mandate's front pages know it: the signed-in wallet (GET /api/me) and the wallet in view (the
 * signed-in one, else the last address entered in this tab, kept under m-view by the front pages).
 */
type Me = { signed_in: boolean; subject: string | null; role: 'user' | 'admin' | null };

class Who {
  known = $state(false);
  wallet = $state<string | null>(null);
  admin = $state(false);
  entered = $state<string | null>(null);
  private asked = false;
  private settle: () => void = () => undefined;
  /** Settles once GET /api/me has answered (or failed). */
  readonly ready = new Promise<void>((r) => { this.settle = r; });

  start() {
    if (this.asked || typeof window === 'undefined') return;
    this.asked = true;
    try { this.entered = sessionStorage.getItem('m-view'); } catch { /* private window */ }
    fetch('/api/me', { credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(async (r) => { if (!r.ok) return; const m = (await r.json()) as Me; this.wallet = m.signed_in ? m.subject : null; this.admin = m.role === 'admin'; })
      .catch(() => undefined)
      .finally(() => { this.known = true; this.settle(); });
  }
  /** The wallet whose coins Research shows. */
  get view(): string | null { return this.wallet ?? this.entered; }
  /** Where Your coins is. */
  get home(): string { return this.wallet || !this.entered ? '/' : `/wallet/${encodeURIComponent(this.entered)}`; }
}
export const who = new Who();
export const shortAddress = (a: string | null) => (a && a.length > 12 ? `${a.slice(0, 4)}…${a.slice(-4)}` : (a ?? ''));
