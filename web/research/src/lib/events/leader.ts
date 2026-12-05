/**
 * Which tab owns the one live stream (13 Oct 2026: Chrome allows six HTTP/1.1 connections per host, the core serves
 * HTTP/1.1, and every tab held its own EventSource, so with several tabs open every new page and fetch queued
 * forever). One tab per browser is the leader and owns the EventSource; the others hear its events over a
 * BroadcastChannel (store.svelte.ts).
 *
 * LockElection, the normal path: the Web Locks API. A visible tab queues for the lock; a hidden tab only takes it when
 * it is free (ifAvailable), so a visible tab is always first in line. The lock is released when the holder resigns,
 * navigates away or crashes, and the next tab in the queue holds it at once.
 *
 * LeaseElection, the fallback where navigator.locks is missing (an insecure origin such as http://<lan-ip>:8787):
 * a lease in localStorage, renewed every second for three, claimed by writing it and reading it back 250 ms later; two tabs
 * that still both win (localStorage reaches other tabs a moment late) settle it in the store, where the higher id steps down.
 * A hidden tab claims only a lease that has been expired for two seconds more, so a visible tab wins.
 *
 * Neither: the store falls back to one stream per tab, as before.
 */
export interface Election {
  readonly leader: boolean;
  /** Ask to lead. queue: wait in line (a visible tab); otherwise take it only if nobody holds it (a hidden tab). */
  want(queue: boolean): void;
  /** Stop asking (a tab that went hidden while waiting). */
  withdraw(): void;
  /** Stop leading; onLose runs before the next tab can take over. */
  resign(): void;
  /** Whether another tab is waiting in line, that is a visible tab that wants the stream. */
  othersWaiting(): Promise<boolean>;
}

type Hooks = { onLead: () => void; onLose: () => void };

class LockElection implements Election {
  leader = false;
  private release: (() => void) | null = null;
  private pending: AbortController | null = null;
  constructor(private name: string, private hooks: Hooks) {}

  want(queue: boolean) {
    if (this.leader || this.pending) return;
    const ac = new AbortController();
    this.pending = ac;
    const opts: LockOptions = queue ? { signal: ac.signal } : { ifAvailable: true };
    navigator.locks.request(this.name, opts, (lock) => {
      if (this.pending === ac) this.pending = null;
      if (!lock) return undefined;
      return new Promise<void>((done) => { this.release = done; this.leader = true; this.hooks.onLead(); });
    }).catch(() => { if (this.pending === ac) this.pending = null; });
  }
  withdraw() { this.pending?.abort(); this.pending = null; }
  resign() {
    if (!this.leader) return;
    this.leader = false;
    const done = this.release;
    this.release = null;
    this.hooks.onLose();
    done?.();
  }
  async othersWaiting() {
    try { return ((await navigator.locks.query()).pending ?? []).some((l) => l.name === this.name); } catch { return false; }
  }
}

type Lease = { id: string; until: number };

class LeaseElection implements Election {
  leader = false;
  private wanting: 'queue' | 'free' | null = null;
  private timer: ReturnType<typeof setInterval> | null = null;
  constructor(private key: string, private id: string, private hooks: Hooks, private visiblePeer: () => boolean) {}

  private read(): Lease | null { try { return JSON.parse(localStorage.getItem(this.key) ?? 'null') as Lease | null; } catch { return null; } }
  private write(l: Lease | null) { try { if (l) localStorage.setItem(this.key, JSON.stringify(l)); else localStorage.removeItem(this.key); } catch { /* storage blocked */ } }
  private tick = () => {
    const now = Date.now();
    const l = this.read();
    if (this.leader) {
      // Another tab claimed it too (a lapsed lease, or two claims at once): the lower id keeps it, as in the store.
      if (l && l.id !== this.id && l.until > now && l.id < this.id) { this.resign(); return; }
      this.write({ id: this.id, until: now + 3000 });
      return;
    }
    if (!this.wanting) return;
    const grace = this.wanting === 'free' ? 2000 : 0;
    if (l && l.until + grace > now) return;
    this.write({ id: this.id, until: now + 3000 });
    setTimeout(() => {
      if (this.leader || !this.wanting || this.read()?.id !== this.id) return;
      this.leader = true;
      this.wanting = null;
      this.hooks.onLead();
    }, 250);
  };
  want(queue: boolean) {
    if (this.leader) return;
    this.wanting = queue ? 'queue' : 'free';
    this.timer ??= setInterval(this.tick, 1000);
    this.tick();
  }
  withdraw() { this.wanting = null; }
  resign() {
    if (!this.leader) return;
    this.leader = false;
    if (this.read()?.id === this.id) this.write(null);
    this.hooks.onLose();
  }
  async othersWaiting() { return this.visiblePeer(); }
}

/** The election this browser supports, or null when tabs cannot talk to each other (one stream per tab). */
export function createElection(name: string, id: string, hooks: Hooks, visiblePeer: () => boolean): Election | null {
  if (typeof window === 'undefined' || typeof BroadcastChannel === 'undefined') return null;
  if (typeof navigator !== 'undefined' && 'locks' in navigator && navigator.locks) return new LockElection(name, hooks);
  try { localStorage.getItem(name); } catch { return null; }
  return new LeaseElection(`${name}.lease`, id, hooks, visiblePeer);
}
