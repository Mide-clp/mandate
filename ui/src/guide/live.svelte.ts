/**
 * The live figures of the Guide.
 * Each budget, cap, count or schedule that a Guide gives is read from the running app. It is never typed into the page.
 * Thus the words cannot become stale.
 * The app gives its own readers. Each reader resolves to a map of figure name to the words of the figure.
 * The app also gives a fallback phrase for each figure.
 * Text marks a figure with {name}. fill() puts in the live value.
 * While the figure loads, or if it cannot be read, fill() puts in the fallback phrase, which says where the figure is.
 * Thus no number is ever invented.
 *
 *   const live = createLive([readBudgets, readSchedules], { cap: 'the cap you set in Settings' });
 *   fill('A run spends at most {cap}.', live)
 */
export type Figures = Record<string, string | undefined>;
export type LiveReader = () => Promise<Figures>;

export class Live {
  /** Figure values. Present only when read live. */
  fig = $state<Figures>({});
  /** True after at least one reader answered. */
  ready = $state(false);
  /** True after each reader settled and none answered. */
  failed = $state(false);
  readonly fallback: Record<string, string>;
  #readers: LiveReader[];

  constructor(readers: LiveReader[] = [], fallback: Record<string, string> = {}) {
    this.#readers = readers;
    this.fallback = fallback;
  }

  /** Runs each reader one time. A reader that throws leaves its figures unread. Returns when all readers settle. */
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

/** A Live that starts to read at once in the browser. It does not read during server rendering. */
export function createLive(readers: LiveReader[] = [], fallback: Record<string, string> = {}): Live {
  const live = new Live(readers, fallback);
  if (typeof window !== 'undefined' && readers.length) void live.refresh();
  return live;
}

/** Replaces each {name} with its live figure, or the fallback phrase. An unknown name stays as written.
 *  Takes a Live, or a plain map of figures with an optional fallback map (for stories and tests). */
export function fill(text: string, live: Live | Figures, fallback: Record<string, string> = {}): string {
  const fig = live instanceof Live ? live.fig : live;
  const fb = live instanceof Live ? live.fallback : fallback;
  return text.replace(/\{(\w+)\}/g, (all, k: string) => fig[k] ?? fb[k] ?? all);
}
