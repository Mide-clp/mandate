/**
 * The freshness line: "Last update hh:mm:ss UTC, n s ago" from the newest event received on the
 * stream or the last query response, never render time. Past the screen's tier the stale banner
 * replaces the line.
 */
const pad = (n: number) => String(n).padStart(2, '0');
export const hhmmss = (d: Date) => `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`;
export const hhmm = (d: Date) => `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;

/** Age words shared with the stale banner: 9 s ago, 3 min ago, 1 h 04 min ago, 1 d 4 h ago. */
export function ageText(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 60) return `${s} s ago`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ago`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} h ${pad(m % 60)} min ago`;
  const d = Math.floor(h / 24);
  return `${d} d ${h % 24} h ago`;
}

import { tierFor } from '#lib/nav/screens';

class Freshness {
  newestAt = $state<string | null>(null);
  now = $state(Date.now());
  private timer: ReturnType<typeof setInterval> | null = null;
  start() { if (!this.timer) this.timer = setInterval(() => { this.now = Date.now(); }, 1000); }
  stop() { if (this.timer) clearInterval(this.timer); this.timer = null; }
  /** Record a timestamp (ISO) if newer than the current one. */
  observe(iso: string | null | undefined) {
    if (!iso) return;
    const t = Date.parse(iso);
    if (Number.isNaN(t)) return;
    if (!this.newestAt || t > Date.parse(this.newestAt)) this.newestAt = new Date(t).toISOString();
  }
  get ageMs(): number | null { return this.newestAt ? this.now - Date.parse(this.newestAt) : null; }
  line(): string {
    if (!this.newestAt) return 'No events yet';
    return `Last update ${hhmmss(new Date(this.newestAt))} UTC, ${ageText(this.ageMs ?? 0)}`;
  }
  stale(pathname: string): boolean { return this.ageMs !== null && this.ageMs > tierFor(pathname); }
}
export const freshness = new Freshness();
