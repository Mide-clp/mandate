/**
 * The Guide's live figures: every budget, cap, cost and schedule the Guide quotes is read from the running mandate,
 * never typed into the page, so the words cannot go stale when Settings change. Five reads, all GET and read only:
 *   GET /api/settings/budgets  the deep dive cap (per_bundle_usd) and the daily cap (daily_usd)
 *   GET /api/controls          each step's switch, its own daily AI budget and today's spend
 *   GET /api/signoff           what a deep dive usually costs (estimate: the median of recent finished ones)
 *   GET /api/stages/find       the data sources, what each reads and how often it checks
 *   GET /api/settings/knobs    the clock times (thesis checks, fact packs, the theme scan), price refresh, caps
 * Text marks a figure with a {token}; fill() puts in the live value, or a plain phrase that names where the figure
 * lives ("the cap you set in Settings") while it loads or if it cannot be read, so no number is ever invented.
 */
import { createQuery } from '@tanstack/svelte-query';
import { keys } from '#lib/query/keys';
import { getBudgets, getKnobs } from '#lib/api/settings';
import { getControls, type StageView } from '#lib/screens/controls/api';
import { getSignoff } from '#lib/screens/signoff/api';
import { getStagePage, type FeedRow } from '#lib/screens/stages/api';

const once = { staleTime: 60_000, retry: false } as const;

/** Dollars in the Guide's words: cents under a dollar ("40 cents"), else two decimals ("$1.70"). */
export const usd = (n: number | null | undefined): string | undefined => {
  if (n == null || !Number.isFinite(n) || n < 0) return undefined;
  if (n === 0) return '$0';
  if (n < 0.01) return `$${n.toFixed(3)}`;
  return n < 1 ? `${Math.round(n * 100)} cents` : `$${n.toFixed(2)}`;
};
/** Dollars as the console's money column prints them ("$0.10"), for the figure tables. */
export const dollars = (n: number | null | undefined): string => (n == null || !Number.isFinite(n) ? 'n/a' : n > 0 && n < 0.01 ? `$${n.toFixed(3)}` : `$${n.toFixed(2)}`);

/** How often, from minutes: "every 10 minutes", "every hour", "every 6 hours", "once a day", "every 7 days". */
export function every(min: number | null | undefined): string | undefined {
  if (min == null || !Number.isFinite(min) || min <= 0) return undefined;
  if (min < 60) return `every ${min} minutes`;
  if (min === 60) return 'every hour';
  if (min % 1440 === 0) return min === 1440 ? 'once a day' : `every ${min / 1440} days`;
  if (min % 60 === 0) return `every ${min / 60} hours`;
  return `every ${min} minutes`;
}

type Knob = { key: string; value?: unknown; default?: unknown };
const knobOf = (sections: { knobs: Knob[] }[] | undefined, key: string): unknown => {
  for (const s of sections ?? []) for (const k of s.knobs ?? []) if (k.key === key) return k.value ?? k.default;
  return undefined;
};

/** The phrase each token falls back to, so a sentence reads right before (or without) its figure. */
const FALLBACK: Record<string, string> = {
  cap: 'your deep dive cap', daily: 'the daily cap you set', typical: 'a few cents',
  feeds: 'each on its own schedule', price: 'on the schedule set in Settings', monitor: 'at the time set in Settings',
  facts: 'at the time set in Settings', themes: 'at the time set in Settings', drafts: 'a few',
  dexcap: 'a capped number of', research: 'its own share of the daily cap',
};

export type Live = {
  /** Token values, present only when read live. */
  fig: Partial<Record<keyof typeof FALLBACK, string>>;
  stages: StageView[];
  feeds: FeedRow[];
  themesOn: boolean | undefined;
  signoffOn: boolean | undefined;
  /** True once at least one read answered. */
  ready: boolean;
};

export function useLive() {
  const budgets = createQuery(() => ({ queryKey: ['settings', 'budgets', 'guide-cap'], queryFn: getBudgets, ...once }));
  const controls = createQuery(() => ({ queryKey: ['controls', 'board'], queryFn: getControls, ...once }));
  const signoff = createQuery(() => ({ queryKey: ['signoff', 'guide'], queryFn: getSignoff, ...once }));
  const find = createQuery(() => ({ queryKey: ['stages', 'page', 'find', 'guide'], queryFn: () => getStagePage('find'), ...once }));
  const knobs = createQuery(() => ({ queryKey: keys.settings.one('knobs'), queryFn: getKnobs, ...once }));

  const live = $derived.by((): Live => {
    const fig: Live['fig'] = {};
    const b = budgets.data?.budgets;
    const n = (v: unknown) => (v == null || v === '' ? NaN : Number(v));
    if (b) {
      const cap = usd(n(b.per_bundle_usd)); if (cap && n(b.per_bundle_usd) > 0) fig.cap = cap;
      const d = usd(n(b.daily_usd)); if (d && n(b.daily_usd) > 0) fig.daily = d;
    }
    const e = signoff.data?.estimate;
    if (e && e.usd != null && e.usd > 0) fig.typical = `${e.typical ? 'about' : 'roughly'} ${usd(e.usd)}`;
    const feeds = (find.data?.feeds ?? []).filter((f) => f.enabled);
    const mins = feeds.map((f) => f.every_minutes).filter((m): m is number => typeof m === 'number' && m > 0);
    if (mins.length) {
      const lo = every(Math.min(...mins)), hi = every(Math.max(...mins));
      fig.feeds = lo === hi ? lo! : `from ${lo} to ${hi}`;
    }
    const sec = knobs.data?.sections as { knobs: Knob[] }[] | undefined;
    const tz = String(knobOf(sec, 'time_zone') ?? '') || undefined;
    const clock = (k: string) => { const v = knobOf(sec, k); return typeof v === 'string' && /^\d{1,2}:\d{2}$/.test(v) ? `at ${v}${tz ? ` ${tz}` : ''}` : undefined; };
    const price = every(n(knobOf(sec, 'price_refresh_minutes'))); if (price) fig.price = price;
    const m = clock('schedule_monitor'); if (m) fig.monitor = m;
    const f = clock('schedule_fact_packs'); if (f) fig.facts = f;
    const t = clock('schedule_themes'); if (t) fig.themes = t;
    const dr = knobOf(sec, 'themes_daily_ai_cap'); if (dr != null && Number.isFinite(n(dr))) fig.drafts = `at most ${n(dr)}`;
    const dx = knobOf(sec, 'feed_dexscreener_daily_cap'); if (dx != null && Number.isFinite(n(dx))) fig.dexcap = `at most ${n(dx)}`;
    const stages = controls.data?.stages ?? [];
    const rb = stages.find((s) => s.key === 'research')?.budget_usd;
    if (rb != null && rb > 0) fig.research = `${dollars(rb)} a day`;
    const themesStage = stages.find((s) => s.key === 'themes');
    return {
      fig, stages, feeds: find.data?.feeds ?? [],
      themesOn: themesStage ? !(themesStage.paused || themesStage.off) : undefined,
      signoffOn: controls.data?.signoff?.on ?? signoff.data?.on,
      ready: !!(budgets.data || controls.data || signoff.data || find.data || knobs.data),
    };
  });
  return { get current() { return live; } };
}

/** Replaces every {token} with its live figure, or the plain phrase that says where the figure lives. */
export function fill(text: string, fig: Live['fig']): string {
  return text.replace(/\{(\w+)\}/g, (all, k: string) => (fig as Record<string, string | undefined>)[k] ?? FALLBACK[k] ?? all);
}
