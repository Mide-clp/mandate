import type { MandateEvent } from './types';
import { createElection, type Election } from './leader';

type Status = 'connecting' | 'open' | 'closed';
type Msg =
  | { t: 'event'; e: MandateEvent }
  | { t: 'status'; status: Status; from: string }
  | { t: 'hello'; from: string; visible: boolean }
  | { t: 'snapshot'; to: string; events: MandateEvent[]; status: Status }
  | { t: 'vis'; from: string; visible: boolean }
  | { t: 'want'; from: string }
  | { t: 'bye'; from: string }
  | { t: 'reconnect' }
  | { t: 'named'; name: string; data: unknown };

/** A hidden leader keeps the stream this long while no tab is visible, then closes it until a tab is shown again. */
export const IDLE_MS = 120_000;
const BEAT_MS = 2000;
const NAME = 'mandate.tape';
/** The named SSE events the core broadcasts (core/internal/api/narration.go putReadMarker). */
export const NAMED = ['read_marker'] as const;

/**
 * The live Tape: one EventSource per browser, not per tab (leader.ts says why and how the leader is chosen). The
 * leader tab owns the stream and posts every event and every change of the connection word on a BroadcastChannel;
 * the other tabs never open a stream and show what the leader posts, so the Connected word is the same everywhere.
 * A new leader resumes from the last sequence it heard (?since=), and the core replays from there, so a hand-over
 * loses nothing. When every tab has been hidden for IDLE_MS the stream closes; the first tab shown reopens it from
 * the last sequence, and the bridge refetches everything after an outage of more than 5 s (the catch-up).
 */
class EventStore {
  events = $state<MandateEvent[]>([]);
  connected = $state(false);
  /** The SSE word: open is Connected, connecting is Reconnecting, closed is Offline (the browser gave up). */
  status = $state<Status>('connecting');
  paused = $state(false);
  lastSeq = $state(0);
  freshSeq = $state(0);
  /** The newest named message (the core's broadcast that is not a table row, such as read_marker), with a counter so the
   *  same message twice still changes it. The bridge maps its name like a topic. */
  named = $state<{ name: string; data: unknown; n: number } | null>(null);
  /** leader owns the stream, follower hears it, solo is the per-tab fallback (no BroadcastChannel). */
  role = $state<'leader' | 'follower' | 'solo'>('follower');
  private es: EventSource | null = null;
  private buffer: MandateEvent[] = [];
  private readonly id = Math.random().toString(36).slice(2) + Date.now().toString(36);
  private chan: BroadcastChannel | null = null;
  private election: Election | null = null;
  private started = false;
  private leaving = false;
  private beat: ReturnType<typeof setInterval> | null = null;
  private idle: ReturnType<typeof setTimeout> | null = null;
  private heardAt = 0;
  private hiddenSince: number | null = null;
  private peers = new Map<string, boolean>();
  readonly limit = 500;

  start(since = 0) {
    if (this.started) return;
    this.started = true;
    this.lastSeq = since;
    if (typeof window === 'undefined') return;
    this.election = createElection(NAME, this.id, { onLead: () => this.lead(), onLose: () => this.follow() }, () => [...this.peers.values()].some(Boolean));
    if (!this.election) { this.role = 'solo'; this.open(); return; }
    this.chan = new BroadcastChannel(NAME);
    this.chan.onmessage = (m) => this.hear(m.data as Msg);
    this.hiddenSince = this.visible() ? null : Date.now();
    this.post({ t: 'hello', from: this.id, visible: this.visible() });
    document.addEventListener('visibilitychange', () => this.onVisibility());
    window.addEventListener('pagehide', () => { this.leaving = true; this.post({ t: 'vis', from: this.id, visible: false }); this.election?.withdraw(); this.election?.resign(); });
    window.addEventListener('pageshow', (e) => { if (e.persisted) { this.leaving = false; this.election?.want(this.visible()); } });
    // A hidden tab takes over only when nobody leads (the leader closed or crashed); the check is cheap.
    setInterval(() => { if (!this.election?.leader && !this.visible() && Date.now() - this.heardAt > BEAT_MS * 3) this.election?.want(false); }, BEAT_MS);
    this.election.want(this.visible());
  }

  private visible() { return typeof document === 'undefined' || document.visibilityState !== 'hidden'; }
  private post(m: Msg) { try { this.chan?.postMessage(m); } catch { /* channel closed */ } }
  private setStatus(s: Status) {
    this.status = s;
    this.connected = s === 'open';
    if (this.role === 'leader') this.post({ t: 'status', status: s, from: this.id });
  }

  private lead() {
    this.role = 'leader';
    this.beat = setInterval(() => this.post({ t: 'status', status: this.status, from: this.id }), BEAT_MS);
    if (this.visible()) { this.open(); return; }
    // Hidden and nobody visible: keep the stream only for what is left of the idle window.
    const left = IDLE_MS - (Date.now() - (this.hiddenSince ?? Date.now()));
    if (left > 0) { this.open(); this.idleIn(left); } else this.setStatus('connecting');
  }
  private follow() {
    this.role = 'follower';
    if (this.beat) clearInterval(this.beat);
    if (this.idle) clearTimeout(this.idle);
    this.beat = this.idle = null;
    this.close();
    this.status = 'connecting';
    this.connected = false;
    this.heardAt = 0;
    this.post({ t: 'bye', from: this.id });
    // Rejoin the line after the others have had their turn (a lease would otherwise go straight back to this tab): a
    // visible tab waits for its turn, a hidden one takes the lead only if nobody else does (the interval in start).
    if (!this.leaving) setTimeout(() => { if (!this.leaving && this.role === 'follower' && this.visible()) this.election?.want(true); }, 1500);
  }
  private idleIn(ms: number) {
    if (this.idle) clearTimeout(this.idle);
    this.idle = setTimeout(() => { this.idle = null; if (this.role === 'leader' && !this.visible()) { this.close(); this.setStatus('connecting'); } }, ms);
  }

  private async onVisibility() {
    const vis = this.visible();
    this.hiddenSince = vis ? null : Date.now();
    this.post({ t: 'vis', from: this.id, visible: vis });
    if (this.role === 'solo') return;
    if (this.role === 'follower') {
      if (vis) { this.election?.want(true); this.post({ t: 'want', from: this.id }); } else this.election?.withdraw();
      return;
    }
    // The leader.
    if (vis) {
      if (this.idle) clearTimeout(this.idle);
      this.idle = null;
      if (!this.es) this.open();
      return;
    }
    if (await this.election?.othersWaiting()) { if (!this.visible()) this.election?.resign(); return; }
    this.idleIn(IDLE_MS);
  }

  private hear(m: Msg) {
    switch (m.t) {
      case 'event': if (this.role !== 'leader') { this.heardAt = Date.now(); this.push(m.e); } break;
      case 'status':
        if (m.from === this.id) break;
        // Two leaders (only the lease can do that, when two tabs claim at once): the higher id steps down.
        if (this.role === 'leader') { if (this.id > m.from) this.election?.resign(); break; }
        this.heardAt = Date.now();
        this.status = m.status;
        this.connected = m.status === 'open';
        break;
      case 'hello':
        this.peers.set(m.from, m.visible);
        if (this.role === 'leader') this.post({ t: 'snapshot', to: m.from, events: $state.snapshot(this.events), status: this.status });
        break;
      case 'snapshot': if (m.to === this.id && this.role === 'follower') { this.heardAt = Date.now(); this.merge(m.events); this.status = m.status; this.connected = m.status === 'open'; } break;
      case 'vis': if (m.visible) this.peers.set(m.from, true); else this.peers.delete(m.from); break;
      case 'want': this.peers.set(m.from, true); if (this.role === 'leader' && !this.visible()) this.election?.resign(); break;
      case 'bye':
        if (this.role === 'follower') { this.status = 'connecting'; this.connected = false; this.heardAt = 0; }
        if (this.role === 'follower' && !this.visible()) this.election?.want(false);
        break;
      case 'reconnect': if (this.role === 'leader') this.reconnect(); break;
      case 'named': if (this.role !== 'leader') this.hearNamed(m.name, m.data); break;
    }
  }

  private open() {
    if (this.es) return;
    // First connect without since: the server starts from its last 200 events. since=0 replayed the whole history
    // (12,043 events measured 11 Oct) and kept every Home query refetching for about 25 s after each load.
    const url = this.lastSeq > 0 ? `/api/research/events?since=${this.lastSeq}` : '/api/research/events';
    const es = new EventSource(url);
    this.es = es;
    this.setStatus('connecting');
    es.onopen = () => this.setStatus('open');
    // EventSource reconnects itself with Last-Event-ID unless the server answered 204 or a non-stream type.
    es.onerror = () => this.setStatus(es.readyState === EventSource.CLOSED ? 'closed' : 'connecting');
    es.onmessage = (m) => { const e = JSON.parse(m.data) as MandateEvent; if (this.push(e)) this.post({ t: 'event', e }); };
    // Named events (core: events.Broadcast, "event: read_marker") never reach onmessage, which hears unnamed messages
    // only; each name the core sends is listened for here and passed on to the other tabs.
    for (const name of NAMED) es.addEventListener(name, (m) => {
      let data: unknown = null;
      try { data = JSON.parse((m as MessageEvent).data); } catch { /* keep null */ }
      this.hearNamed(name, data);
      this.post({ t: 'named', name, data });
    });
  }
  private hearNamed(name: string, data: unknown) { this.named = { name, data, n: (this.named?.n ?? 0) + 1 }; }
  private close() { this.es?.close(); this.es = null; }

  private push(e: MandateEvent): boolean {
    if (e.seq <= this.lastSeq) return false;
    this.lastSeq = e.seq;
    if (this.paused) { this.buffer.push(e); return true; }
    this.events = [e, ...this.events].slice(0, this.limit);
    this.freshSeq = e.seq;
    return true;
  }
  /** The leader's history for a tab that just opened (newest first, as events is kept). */
  private merge(list: MandateEvent[]) {
    const bySeq: Record<number, MandateEvent> = {};
    for (const e of [...list, ...this.events, ...this.buffer]) bySeq[e.seq] = e;
    const all = Object.values(bySeq).sort((a, b) => b.seq - a.seq).slice(0, this.limit);
    if (!all.length) return;
    this.buffer = [];
    this.events = all;
    this.lastSeq = Math.max(this.lastSeq, all[0].seq);
    this.freshSeq = this.lastSeq;
  }
  togglePause() {
    this.paused = !this.paused;
    if (!this.paused && this.buffer.length) { this.events = [...this.buffer.reverse(), ...this.events].slice(0, this.limit); this.buffer = []; }
  }
  stop() { this.close(); this.connected = false; this.status = 'closed'; }
  /** Reconnect after the browser gave up (the stale banner's Reconnect button); a follower asks the leader. */
  reconnect() {
    if (this.role === 'follower') { this.post({ t: 'reconnect' }); return; }
    this.close();
    this.open();
  }
}

export const tape = new EventStore();
