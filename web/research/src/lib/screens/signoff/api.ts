/**
 * Sign-off before deep research (core/internal/signoff, migration 0032). The list and every sentence come from the
 * core; the console formats the clock and money only.
 */
import { api } from '#lib/api';

export type SignoffRow = {
  id: string; name: string; label: string; symbol?: string; kind: string; chain?: string; identifier: string; url?: string;
  links: Record<string, unknown>; feeds: string[]; subject_id?: string;
  state: 'waiting' | 'rejected' | 'approved';
  priority: number; rating: string; score: number; band: 'strong' | 'fair' | 'weak';
  one_line: string; why: string[]; red_flags: string[]; questions: string[];
  /** Labels in chip order, why a feed listed it, and the Scout's one-line thesis. */
  labels?: string[]; reason?: string; thesis?: string;
  scout_cost_usd: number | null; waiting_since: string; waited_s: number;
  decided_at?: string; decided_by?: string; stuck: boolean; in_research: boolean; job_id?: string;
  /** Approved: its deep dive's state (queued, running, done, failed) and, while queued, what it waits for in the core's
   * plain words (job_wait), when it starts (job_next) and the worker's raw reason (job_raw) for the detail. */
  job_state?: string; job_wait?: string; job_next?: string; job_raw?: string;
};
/** What a deep dive costs: usd is what one usually costs (the median of recent finished ones when typical), max_usd
 * the most one may cost; text and each are the core's words ("usually about $0.13, at most $0.84"). */
export type SignoffEstimate = {
  usd: number | null; max_usd: number | null; typical: boolean; samples: number; text: string; each: string;
  partial: boolean; waiting: boolean; sentence?: string;
};

/** Money in the sign-off words: two decimals, three only under a cent. */
export const money = (x: number) => (x > 0 && x < 0.01 ? `$${x.toFixed(3)}` : `$${x.toFixed(2)}`);

/** What n deep dives cost, in the same words as one: "usually about $0.26, at most $1.68". */
export function costOf(e: SignoffEstimate | undefined, n: number): string {
  if (!e || e.usd === null) return 'not sized yet';
  const head = `${e.typical ? 'usually about' : 'about'} ${money(e.usd * n)}`;
  return e.typical && e.max_usd !== null && e.max_usd > e.usd ? `${head}, at most ${money(e.max_usd * n)}` : head;
}
export type SignoffBoard = {
  on: boolean; waiting: SignoffRow[]; rejected: SignoffRow[]; approved: SignoffRow[];
  estimate: SignoffEstimate; total_text: string; head: string; detail: string; research_paused: boolean;
};
export type SignoffDecision = 'approve' | 'reject' | 'reopen';
export type SignoffOutcome = { id: string; label: string; ok: boolean; job_id?: string; reason?: string };
export type SignoffAnswer = { outcomes: SignoffOutcome[]; changed: number; sentence: string };

export const getSignoff = () => api.get<SignoffBoard>('/api/signoff');
export const postSignoff = (d: SignoffDecision, ids: string[]) => api.post<SignoffAnswer>(`/api/signoff/${d}`, { ids });

/** The links a find carries, as [label, href] pairs: its source page first, then the feeds' own links. */
export function sourcesOf(r: SignoffRow): { label: string; href: string }[] {
  const out: { label: string; href: string }[] = [];
  const seen = new Set<string>();
  const add = (label: string, href: unknown) => {
    if (typeof href !== 'string' || !/^https?:\/\//.test(href) || seen.has(href)) return;
    seen.add(href);
    out.push({ label, href });
  };
  add('Source page', r.url);
  for (const [k, v] of Object.entries(r.links ?? {})) {
    const word = k.replace(/_/g, ' ');
    if (Array.isArray(v)) v.forEach((x, i) => add(`${word} ${i + 1}`, typeof x === 'string' ? x : (x as { url?: string })?.url));
    else add(word, typeof v === 'string' ? v : (v as { url?: string })?.url);
  }
  return out.slice(0, 6);
}

/** "2 h 10 min", "45 min", "3 days": how long a find has waited. */
export function waited(s: number): string {
  if (s < 60) return 'under a minute';
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  if (h < 48) return m % 60 ? `${h} h ${m % 60} min` : `${h} h`;
  return `${Math.floor(h / 24)} days`;
}
