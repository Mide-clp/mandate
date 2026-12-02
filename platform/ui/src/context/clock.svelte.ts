/**
 * A one-second clock for relative times and datelines (platform/ui; from the research console's freshness store).
 * start() is idempotent; a console starts it in its layout. Time words are UTC.
 */
const pad = (n: number) => String(n).padStart(2, '0');
export const hhmmss = (d: Date) => `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`;
export const hhmm = (d: Date) => `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;

/** Age words: 9 s ago, 3 min ago, 1 h 04 min ago, 1 d 4 h ago. */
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

const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
/** "Sat 8 Nov 2026" in UTC. */
export const dateWords = (d: Date) => `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}`;

class Clock {
  now = $state(Date.now());
  private timer: ReturnType<typeof setInterval> | null = null;
  start() { if (!this.timer && typeof window !== 'undefined') this.timer = setInterval(() => { this.now = Date.now(); }, 1000); }
  stop() { if (this.timer) clearInterval(this.timer); this.timer = null; }
  /** Pin the clock (stories, screenshots). */
  set(ms: number) { this.stop(); this.now = ms; }
}
export const clock = new Clock();
