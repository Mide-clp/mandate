// The team the shell is showing: who the caller is to it, and the few figures the shell itself prints (team name,
// signatures needed, the Home and Problems badges, Needs you, unread messages, stopped or paused). Screens read
// their own data; this is only what the frame needs. Every read is /api/t/{team}/..., scoped by the core.
import { getContext, setContext } from 'svelte';
import { api, teamPath, send, ApiError } from '$lib/api';
import type { Kill, Me, Messages, Policy, RunRow, Treasury, Proposal } from '$lib/types';

export class TeamState {
  id: number;
  me = $state<Me | null>(null);
  treasury = $state<Treasury | null>(null);
  policy = $state<Policy | null>(null);
  messages = $state<Messages | null>(null);
  kill = $state<Kill | null>(null);
  runs = $state<RunRow[]>([]);
  proposals = $state<Proposal[]>([]);
  /** How many closer looks the team has (GET reviews, as the Closer looks page reads it); null until read. */
  reviewCount = $state<number | null>(null);
  loading = $state(true);
  /** 404: no such team, or not a member (the API does not say which). */
  missing = $state(false);
  error = $state('');

  constructor(id: number) {
    this.id = id;
  }

  path = (rest: string) => teamPath(this.id, rest);

  get access() {
    return this.me?.access ?? 'viewer';
  }
  /** Members (and the operator) may change the team; a visitor reads the demo team only. */
  get canWrite() {
    return this.access === 'member' || this.access === 'admin';
  }
  get name() {
    return this.me?.team?.name ?? this.treasury?.name ?? '';
  }
  get isDemo() {
    return !!this.me?.team?.is_demo;
  }
  get broken() {
    return (this.policy?.lines ?? []).filter((l) => l.state === 'breached').length;
  }
  get openProblems() {
    return (this.policy?.lines ?? []).filter((l) => l.open_breach).length;
  }
  /** What needs a person now: investigations waiting for a yes, fixes waiting for signatures. */
  get needs() {
    return this.runs.filter((r) => r.status === 'waiting').length + this.proposals.filter((p) => p.status === 'filed' || p.status === 'approved').length;
  }
  /** Closer looks is listed only once the team has one (audit S9); its page still opens from a link. */
  get hasReviews() {
    return (this.reviewCount ?? 0) > 0;
  }
  get unread() {
    return this.messages?.unread ?? 0;
  }
  get stopped() {
    return !!this.kill?.killed && !this.kill.by_service;
  }
  get pausedForEveryone() {
    return !!this.kill?.killed && this.kill.by_service;
  }

  async load() {
    this.loading = true;
    try {
      this.me = await api<Me>(this.path('me'));
      if (!this.me.team || this.me.team.id !== this.id) throw new ApiError(404, 'no_team', '');
    } catch (e) {
      this.missing = e instanceof ApiError && (e.status === 404 || e.status === 401);
      this.error = this.missing ? '' : e instanceof ApiError ? e.sentence : 'Mandate did not answer. Check your connection and try again.';
      this.loading = false;
      return;
    }
    const [t, p, m, k, r, pr, rv] = await Promise.allSettled([
      api<Treasury>(this.path('treasury')),
      api<Policy>(this.path('policy')),
      api<Messages>(this.path('messages')),
      api<Kill>(this.path('kill')),
      api<RunRow[]>(this.path('runs')),
      api<Proposal[]>(this.path('proposals')),
      api<unknown[]>(this.path('reviews'))
    ]);
    if (t.status === 'fulfilled') this.treasury = t.value;
    if (p.status === 'fulfilled') this.policy = p.value;
    if (m.status === 'fulfilled') this.messages = m.value;
    if (k.status === 'fulfilled') this.kill = k.value;
    if (r.status === 'fulfilled') this.runs = r.value ?? [];
    if (pr.status === 'fulfilled') this.proposals = pr.value ?? [];
    this.reviewCount = rv.status === 'fulfilled' ? (rv.value ?? []).length : 0;
    this.loading = false;
  }

  async setStopped(on: boolean) {
    this.kill = await api<Kill>(this.path('kill'), send('PUT', { on }));
  }
  async markRead() {
    if (!this.unread || !this.canWrite) return;
    await api(this.path('messages/read'), send('POST', {}));
    this.messages = await api<Messages>(this.path('messages'));
  }
}

const KEY = Symbol('team');
export const setTeam = (t: TeamState) => setContext(KEY, t);
export const getTeam = () => getContext<TeamState>(KEY);
