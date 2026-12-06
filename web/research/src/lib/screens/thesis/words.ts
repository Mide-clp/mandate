/**
 * The thesis in words (pure). The rating is the engine's own word, framed as the research's rating; nothing here adds
 * a buy or sell word of its own.
 */
import type { ThesisPredicate, ThesisState, ThesisStateRow, ThesisVersion, ThesisView } from './api';
import { who } from '#lib/mandate/me.svelte';

export type ChipTone = 'ok' | 'warn' | 'danger' | 'neutral' | 'live';
export const TONE: Record<ThesisState, ChipTone> = {
  active: 'ok', tripping: 'warn', stale: 'warn', broken: 'danger', proposed: 'warn', building: 'neutral', failed: 'danger', none: 'neutral', unlisted: 'neutral', not_applicable: 'neutral',
};
export const isNoThesis = (s: ThesisState) => s === 'none' || s === 'unlisted' || s === 'not_applicable';

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/** Each condition's live state counted, "not checked yet" apart from holding. */
export function tally(ps: ThesisPredicate[] | undefined) {
  const t = { holding: 0, tripping: 0, breached: 0, unevaluable: 0, unchecked: 0, total: ps?.length ?? 0 };
  for (const p of ps ?? []) {
    if (p.state === 'holding' && !p.last_checked_at) t.unchecked++;
    else t[p.state]++;
  }
  return t;
}

/** The standing version's state in one sentence, in the one state set: Intact, At risk, Broken. */
export function statusLine(v: ThesisVersion): string {
  const t = tally(v.predicates);
  if (v.status === 'broken') return `Broken: ${t.breached ? `${plural(t.breached, 'condition')} broken` : 'a fatal condition broke'}, so the research no longer stands.`;
  if (t.breached || t.tripping) {
    const parts = [t.breached ? `${plural(t.breached, 'condition')} broken` : '', t.tripping ? `${plural(t.tripping, 'condition')} at risk` : ''].filter(Boolean);
    return `At risk: ${parts.join(' and ')}; the rest are intact.`;
  }
  if (t.total && t.unchecked === t.total && !who.admin) return 'Intact. First check tonight.';
  if (t.total && t.unchecked === t.total) return `Intact, not checked yet: the first check reads all ${plural(t.total, 'condition')}.`;
  return `Intact: ${t.unevaluable ? `every condition it can read is intact; ${plural(t.unevaluable, 'condition')} cannot be checked` : 'every condition is intact'}.`;
}

/** The research's rating in the engine's own word, then the conviction, the horizon and the evidence behind it:
 *  "Rating Hold · conviction 2/5 · 12 month horizon, on low evidence". */
export function stanceLine(v: ThesisVersion): string {
  const word = v.stance ? v.stance[0].toUpperCase() + v.stance.slice(1) : 'not given';
  const bits = [`Rating ${word}`];
  if (v.conviction !== null) bits.push(`conviction ${v.conviction}/5`);
  bits.push(`${v.horizon_months} month horizon`);
  return `${bits.join(' · ')}, on ${v.confidence} evidence.`;
}

const STATUS: Record<string, string> = { active: 'Intact', broken: 'Broken', proposed: 'Proposed', superseded: 'Superseded', closed: 'Closed' };
export const statusWord = (s: string) => STATUS[s] ?? s;

/** A version-history line: "Superseded 12 Oct: accepted a newer proposal." */
export function versionWhy(v: ThesisVersion): string {
  if (v.status === 'superseded' || v.status === 'closed') return v.supersede_reason ? v.supersede_reason : '';
  return '';
}

export const day = (iso: string | null | undefined) => {
  if (!iso) return '';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
};
/** "Tue 13 Oct, 21:30 UTC" */
export const when = (iso: string | null | undefined) => {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const wd = d.toLocaleDateString('en-GB', { weekday: 'short', timeZone: 'UTC' });
  return `${wd} ${day(iso)}, ${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')} UTC`;
};

/** The newest check of the standing version's conditions. */
export const lastChecked = (v: ThesisView) => v.current?.last_checked_at ?? null;

/** What needs the user from the thesis states: each proposed version, then each out of date one (unless its
 *  successor already waits), then each failed build (a failed rebuild beside a standing version too). */
export function thesisNeeds(rows: ThesisStateRow[] | undefined): { key: string; text: string; href: string; tone: 'warn' | 'act' }[] {
  const out: { key: string; text: string; href: string; tone: 'warn' | 'act' }[] = [];
  for (const r of rows ?? []) {
    if (r.state === 'proposed') out.push({ key: `thesis-proposed-${r.subject_id}`, text: `${r.name}'s new thesis waits for you to accept or reject it.`, href: `/research/coin/${r.subject_id}#thesis`, tone: 'act' });
  }
  for (const r of rows ?? []) {
    if (r.stale && !r.stale_waiting) {
      const which = r.stale_scope ? ` for ${r.stale_scope}` : '';
      // a held asset keeps its locked trade thesis: newer research is information, never a call to rebuild it
      const then = r.locked ? ' The position keeps its locked conditions.' : ' Build again from its page.';
      out.push({ key: `thesis-stale-${r.subject_id}`, text: `${r.name}'s ${r.locked ? 'research thesis' : 'thesis'}${which} is out of date: ${r.stale_short ?? 'newer research disagrees'}.${then}`, href: `/research/coin/${r.subject_id}#thesis`, tone: 'warn' });
    }
  }
  for (const r of rows ?? []) {
    if (r.state === 'failed') out.push({ key: `thesis-failed-${r.subject_id}`, text: `${r.name}'s thesis build failed: ${r.reason ?? 'it stopped'}. Build again from its page.`, href: `/research/coin/${r.subject_id}#thesis`, tone: 'warn' });
    else if (r.build_failed) out.push({ key: `thesis-failed-${r.subject_id}`, text: `${r.name}'s thesis rebuild failed: ${r.reason ?? 'it stopped'}. Its current version still stands.`, href: `/research/coin/${r.subject_id}#thesis`, tone: 'warn' });
  }
  return out;
}
