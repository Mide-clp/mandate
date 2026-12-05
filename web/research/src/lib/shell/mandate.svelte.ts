/**
 * Shell state the top bar, the phone kill switch bar, Button (primary demotion while paused),
 * the document title and the favicon read. Fed by the layout's queries and the SSE bridge.
 */
export type MandateState = 'running' | 'stopping' | 'paused' | 'budget' | 'unknown';

class Mandate {
  state = $state<MandateState>('unknown');
  queued = $state(0);
  running = $state(0);
  needsYou = $state(0);
  /** Sections paused from Controls (migration 0032): stage keys, 'all' for Pause everything. Read from the settings rows. */
  pausedStages = $state<string[]>([]);
  /** Finds waiting for sign-off before their deep dive, from the Needs you row (0032). */
  signoff = $state(0);
  /** The operator's own jobs held by an AI service's own cap or switch (GET /api/needs_you service_wait), or null. */
  serviceWait = $state<{ count: number; sentence: string; pill: string } | null>(null);
  pausedAt = $state<string | null>(null);
  budgetCap = $state<string | null>(null);
  /** "abort" or "finish": the Tune setting "Running jobs when stopped". */
  stopMode = $state<'abort' | 'finish'>('abort');
  readonly paused = $derived(this.state === 'paused' || this.state === 'budget');

  private plural(n: number, noun: string) { return `${n} ${noun}${n === 1 ? '' : 's'}`; }

  /** The exact state sentence (headers skill). */
  sentence(): string {
    const pad = (n: number) => String(n).padStart(2, '0');
    const at = this.pausedAt ? (() => { const d = new Date(this.pausedAt); return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())} UTC`; })() : 'n/a';
    switch (this.state) {
      case 'running':
        return this.queued + this.running === 0
          ? 'Mandate is running. Nothing queued.'
          : `Mandate is running. ${this.plural(this.queued, 'job')} queued, ${this.running} running.`;
      case 'stopping':
        return `Stopping. ${this.plural(this.running, 'running job')} ${this.stopMode === 'abort' ? 'being cancelled' : 'finishing'}.`;
      case 'paused': return `Mandate paused at ${at} by you.`;
      case 'budget': return `Mandate stopped at ${at}: daily budget ${this.budgetCap ?? 'n/a'} reached.`;
      default: return 'Mandate state unknown.';
    }
  }
  /** Title prefix precedence: n need you, Paused, Running, none. */
  /** Paused or Running, for the tab title's tail; null when idle. The action item count is apart (documentTitle). */
  titleState(): string | null {
    if (this.paused) return 'Paused';
    if (this.running > 0) return 'Running';
    return null;
  }
  /**
   * The browser tab title, the page first and the count last (18 Oct 2026): "PUMP · Research desk (9)",
   * "Research · Research desk · Running". The one writer is the layout's <title>.
   */
  documentTitle(title: string): string {
    const state = this.titleState();
    return `${title} · Research desk${this.needsYou > 0 ? ` (${this.needsYou})` : ''}${state ? ` · ${state}` : ''}`;
  }
}
export const mandate = new Mandate();
