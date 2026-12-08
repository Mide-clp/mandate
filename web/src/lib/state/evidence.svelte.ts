// "Where a figure comes from": each Fig opens its source in the detail panel (the sheet on a phone).
// A trail lets the reader go up through a figure's parents and back.
// The panel reads each fact one time from /api/t/{team}/facts/{id}, or for a check-up from /api/checkups/{id}/facts/{id}.
// A figure from a published source, such as the Solana security standard, has a negative id. It opens the same way.
import { getContext, setContext } from 'svelte';
import { api, teamPath, ApiError } from '$lib/api';
import { getFact } from '$lib/checkup';
import type { FactFull } from '$lib/types';

export class Evidence {
  trail = $state<number[]>([]);
  fact = $state<FactFull | null>(null);
  error = $state('');
  loading = $state(false);
  private cache = new Map<number, FactFull>();
  /** A team's id, or the base path of a check-up's facts ("/api/checkups/{id}/"). */
  constructor(public team: number | string) {}
  /** The base path for this panel's facts and source answers: "/api/t/1/" or "/api/checkups/{id}/". */
  get base() {
    return typeof this.team === 'number' ? teamPath(this.team, '') : this.team;
  }
  /** A figure that the page already knows, from a published source. It opens without a read. */
  register(f: FactFull) {
    this.cache.set(f.id, f);
  }

  get open() {
    return this.trail.length > 0;
  }
  get current() {
    return this.trail[this.trail.length - 1] ?? null;
  }

  /** Opens a figure. push keeps the trail, for a parent opened from the panel. Without push, a new trail starts. */
  async show(id: number, push = false) {
    this.trail = push ? [...this.trail, id] : [id];
    await this.load(id);
  }
  /** Go back to the nth figure of the trail. */
  async back(i: number) {
    const id = this.trail[i];
    this.trail = this.trail.slice(0, i + 1);
    await this.load(id);
  }
  close() {
    this.trail = [];
    this.fact = null;
    this.error = '';
  }
  /** A figure that the panel already knows, such as a parent, needs no second read. */
  labelOf(id: number) {
    return this.cache.get(id)?.label ?? '';
  }

  private async load(id: number) {
    const hit = this.cache.get(id);
    if (hit) {
      this.fact = hit;
      this.error = '';
      return;
    }
    this.loading = true;
    try {
      const f = typeof this.team === 'number' ? await api<FactFull>(teamPath(this.team, `facts/${id}`)) : await getFact(this.team, id);
      this.cache.set(id, f);
      for (const p of f.parents ?? []) if (!this.cache.has(p.id) && p.parents?.length) this.cache.set(p.id, p);
      if (this.current === id) {
        this.fact = f;
        this.error = '';
      }
    } catch (e) {
      this.error = e instanceof ApiError ? e.sentence : 'Mandate could not load where this number came from. Try again.';
    } finally {
      this.loading = false;
    }
  }
}

const KEY = Symbol('evidence');
export const setEvidence = (e: Evidence) => setContext(KEY, e);
export const getEvidence = () => getContext<Evidence | undefined>(KEY);
