/**
 * The Guide's live figures (platform/ui guide, PLATFORM-CHANGES S6; from the research console's live.svelte.ts with
 * its reads taken out). Every budget, cap, count or schedule a Guide quotes is read from the running app, never typed
 * into the page, so the words cannot go stale. The app passes its own readers (each resolves to a map of figure name
 * to the figure's words) and a fallback phrase per figure; text marks a figure with {name}, and fill() puts in the live
 * value, or the fallback phrase that says where the figure lives while it loads or if it cannot be read, so no number
 * is ever invented.
 *
 *   const live = createLive([readBudgets, readSchedules], { cap: 'the cap you set in Settings' });
 *   fill('A run spends at most {cap}.', live)
 */
export type Figures = Record<string, string | undefined>;
export type LiveReader = () => Promise<Figures>;

export class Live {
  /** Figure values, present only when read live. */
  fig = $state<Figures>({});
  /** True once at least one reader answered. */
  ready = $state(false);
  /** True once every reader has settled and none answered. */
  failed = $state(false);
  readonly fallback: Record<string, string>;
  #readers: LiveReader[];

  constructor(readers: LiveReader[] = [], fallback: Record<string, string> = {}) {
    this.#readers = readers;
    this.fallback = fallback;
  }

  /** Runs every reader once; a reader that throws leaves its figures unread. Returns when all have settled. */
  async refresh(): Promise<void> {
    const results = await Promise.allSettled(this.#readers.map((r) => r()));
    let any = false;
    const next: Figures = { ...this.fig };
    for (const r of results) {
      if (r.status !== 'fulfilled' || !r.value) continue;
      any = true;
      for (const [k, v] of Object.entries(r.value)) if (v != null && v !== '') next[k] = v;
    }
    this.fig = next;
    if (any) this.ready = true;
    this.failed = !any && !this.ready;
  }

  /** The live figure, or its fallback phrase, or undefined. */
  get(name: string): string | undefined { return this.fig[name] ?? this.fallback[name]; }
}

/** A Live that starts reading at once in the browser (no reads during server rendering). */
export function createLive(readers: LiveReader[] = [], fallback: Record<string, string> = {}): Live {
  const live = new Live(readers, fallback);
  if (typeof window !== 'undefined' && readers.length) void live.refresh();
  return live;
}

/** Replaces every {name} with its live figure, or the fallback phrase; an unknown name stays as written. Takes a Live,
 *  or a plain map of figures with an optional fallback map (for stories and tests). */
export function fill(text: string, live: Live | Figures, fallback: Record<string, string> = {}): string {
  const fig = live instanceof Live ? live.fig : live;
  const fb = live instanceof Live ? live.fallback : fallback;
  return text.replace(/\{(\w+)\}/g, (all, k: string) => fig[k] ?? fb[k] ?? all);
}
