/**
 * SSE feeds the query cache (memo): per event, patch [entity, entity_id] and queue [entity] for
 * invalidation; topic rules add keys; queued keys flush in one invalidateQueries per key after
 * 250 ms of quiet; a reconnect after more than 5 s invalidates everything once. Events from before the page loaded
 * are history and only feed the tape. No second socket.
 */
import { watch } from 'runed';
import type { QueryClient } from '@tanstack/svelte-query';
import { tape } from './store.svelte';
import { freshness } from '#lib/shell/freshness.svelte';
import type { MandateEvent } from './types';

const extra: Record<string, string[]> = {
  'run.finished': ['spend', 'digest', 'needs_you'], 'bundle.finished': ['spend', 'digest', 'needs_you'],
  'provider.cooldown': ['provider', 'needs_you'], 'gate.decided': ['candidate', 'needs_you'], 'scout.verdict': ['candidate', 'needs_you', 'signoff', 'subject'],
  // sign-off and pause controls (migration 0032)
  'candidate.signoff': ['signoff', 'needs_you', 'job', 'subject', 'controls'],
  'report.created': ['report'], 'report.scored': ['report'], 'kill_switch': ['settings'], 'read_marker': ['digest', 'read_marker'],
  // in-app notifications (core/internal/notify): created, read, resolved, prefs; one rule for the family
  'notification.*': ['notifications'],
};
/** The keys a topic queues: its exact entry plus any 'family.*' entry whose prefix it starts with. */
export function keysFor(topic: string): string[] {
  const out = [...(extra[topic] ?? [])];
  for (const [k, v] of Object.entries(extra)) if (k.endsWith('.*') && topic.startsWith(k.slice(0, -1))) out.push(...v);
  return out;
}

export function startBridge(qc: QueryClient) {
  const pending = new Map<string, readonly unknown[]>();
  let timer: ReturnType<typeof setTimeout> | null = null;
  let seen = 0;
  let offlineSince: number | null = null;
  const flush = () => { for (const k of pending.values()) qc.invalidateQueries({ queryKey: [...k] }); pending.clear(); timer = null; };
  // Coalescing: queued keys flush in one invalidateQueries per key after 250 ms of quiet (the core polls once a second).
  const queueKey = (k: readonly unknown[]) => { pending.set(JSON.stringify(k), k); if (timer) clearTimeout(timer); timer = setTimeout(flush, 250); };
  const queue = (k: string) => queueKey([k]);
  // Events older than the page are history: they feed the tape and the freshness line but never invalidate a query
  // (the queries just loaded) and never reach a highlighter. A small allowance covers clock skew with the core.
  const mountedAt = Date.now() - 2000;
  const apply = (e: MandateEvent) => {
    freshness.observe(e.ts);
    if (Date.parse(e.ts) < mountedAt) return;
    if (e.entity && e.entity_id) {
      qc.setQueryData([e.entity, e.entity_id], (old: unknown) => (old && typeof old === 'object' ? { ...(old as object), ...(e.payload ?? {}) } : old));
      queue(e.entity);
    }
    for (const k of keysFor(e.topic)) queue(k);
    // the stage rail and pages (GET /api/stages) move with anything that moves a find, a deep dive or a job
    if (['candidate', 'bundle', 'job', 'subject', 'report', 'controls'].includes(e.entity) || e.topic.startsWith('controls.')) queue('stages');
    // a theme found, drafted, adopted or flipped (core/internal/themes): the Themes pages, the rail's Themes station
    if (e.entity === 'theme') { queue('themes'); queue('stages'); }
    // a pause or resume from Controls: the top bar mark (settings), the queue and Needs you
    if (e.topic.startsWith('controls.')) for (const k of ['settings', 'job', 'needs_you', 'signoff']) queue(k);
    const sid = (e.payload as Record<string, unknown> | null)?.subject_id;
    if (typeof sid === 'string' && (e.topic === 'report.created' || e.topic === 'report.scored')) queueKey(['subject', sid]);
  };
  watch(() => tape.freshSeq, (seq) => {
    if (!seq || seq <= seen) return;
    const fresh = tape.events.filter((e) => e.seq > seen).reverse();
    seen = seq;
    for (const e of fresh) apply(e);
  });
  // Named messages (the read marker) are not table rows: no seq and no history, so each one is applied as it comes.
  watch(() => tape.named, (m) => { if (m) for (const k of keysFor(m.name)) queue(k); });
  watch(() => tape.connected, (up) => {
    if (!up) { offlineSince ??= Date.now(); return; }
    if (offlineSince && Date.now() - offlineSince > 5000) qc.invalidateQueries();
    offlineSince = null;
  });
}
