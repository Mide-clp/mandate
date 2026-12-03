// P1 "Where a figure comes from": any Fig opens it in the screen's detail panel (the sheet on phone). A trail lets
// the reader walk up through a figure's parents and back. Facts are read once from /api/t/{team}/facts/{id}.
import { getContext, setContext } from 'svelte';
import { api, teamPath, ApiError } from '$lib/api';
import type { FactFull } from '$lib/types';

export class Evidence {
  trail = $state<number[]>([]);
  fact = $state<FactFull | null>(null);
  error = $state('');
  loading = $state(false);
  private cache = new Map<number, FactFull>();
  constructor(public team: number) {}

  get open() {
    return this.trail.length > 0;
  }
  get current() {
    return this.trail[this.trail.length - 1] ?? null;
  }

  /** Open a figure. push keeps the trail (a parent opened from the panel); otherwise the trail starts again. */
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
  /** A figure the panel already knows (a parent) needs no second read. */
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
      const f = await api<FactFull>(teamPath(this.team, `facts/${id}`));
      this.cache.set(id, f);
      for (const p of f.parents ?? []) if (!this.cache.has(p.id) && p.parents?.length) this.cache.set(p.id, p);
      if (this.current === id) {
        this.fact = f;
        this.error = '';
      }
    } catch (e) {
      this.error = e instanceof ApiError ? e.sentence : 'The figure could not be read.';
    } finally {
      this.loading = false;
    }
  }
}

const KEY = Symbol('evidence');
export const setEvidence = (e: Evidence) => setContext(KEY, e);
export const getEvidence = () => getContext<Evidence | undefined>(KEY);
