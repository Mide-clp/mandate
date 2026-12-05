/**
 * The Subject page's derived view: everything it prints, computed from the subject, its latest report, the report's
 * researcher output (runs.report: the call, the time frame and the valuation) and its evidence. No sentence here is
 * filler: each one is a report field, a count, or a fixed plain-language label naming what is missing.
 */
import type { SubjectRow, FullReport, Evidence, RunOutput, Attack } from './api';
import type { ClaimRow, Topic } from './types';
import type { SpecimenClaim } from '#lib/specimen/stage';
import { stanceOf, weightOf, firstSentence, host, plural, scoreText, componentWord, when, verdictWord } from './copy';

export function symOf(s: SubjectRow): string {
  const id = (s.identifier ?? '').replace(/[^a-z0-9]/gi, '');
  if (id && id.length <= 5) return id.toUpperCase();
  const name = (s.name ?? s.identifier ?? '?').replace(/[^a-z0-9 ]/gi, '').trim();
  const words = name.split(/\s+/).filter(Boolean);
  if (words.length > 1) return words.slice(0, 3).map((w) => w[0]).join('').toUpperCase();
  return name.slice(0, 3).toUpperCase();
}
/** A stable hue per asset, so the medallion's metal is the same on every visit. */
export function hueOf(id: string): number { let h = 0; for (const c of id) h = (h * 31 + c.charCodeAt(0)) >>> 0; return h % 360; }

export function claimRows(evidence: Evidence[]): ClaimRow[] {
  return evidence.map((e, k) => ({ k, stance: stanceOf(e), claim: e.claim, component: e.component ?? null, reliability: e.reliability, weight: weightOf(e.reliability), url: e.source_url, excerpt: e.excerpt }))
    .sort((a, b) => b.weight - a.weight || (a.stance === b.stance ? a.k - b.k : a.stance === 'for' ? -1 : 1));
}
export const specimenClaims = (evidence: Evidence[]): SpecimenClaim[] =>
  evidence.map((e) => ({ stance: stanceOf(e), weight: weightOf(e.reliability) / 100, text: e.claim, source: host(e.source_url) }));

export function basisLine(r: FullReport | null): string {
  const p = r?.score_components?.penalty ?? 0;
  if (!r?.score_components?.components) return 'The score has no component breakdown.';
  return p ? `Score is the sum of component points, less ${scoreText(p)} for risks.` : 'Score is the sum of component points.';
}

/** What would prove the report wrong: the devil's advocate's first resolving fact, else the first sentence of the case against. */
export function wrongIf(r: FullReport | null, attacks: Attack[]): string {
  const fact = attacks.find((a) => a.resolving_fact)?.resolving_fact;
  if (fact) return fact;
  return firstSentence(r?.counter_thesis);
}

export function topics(r: FullReport, out: RunOutput | null, evidence: Evidence[], attacks: Attack[]): Topic[] {
  const rows = claimRows(evidence);
  const forRows = rows.filter((x) => x.stance === 'for');
  const againstRows = rows.filter((x) => x.stance === 'against');
  const date = when(r.created_at, false);
  const t: Topic[] = [];
  t.push({
    title: 'The call',
    found: { text: r.thesis || 'The report gave no thesis.', source: `The researcher's thesis · ${date}` },
    against: { text: r.counter_thesis || 'The report gave no case against.', source: `The researcher's case against · ${date}` },
  });
  const top = forRows[0], worst = againstRows[0], attack = attacks[0];
  t.push({
    title: 'The evidence',
    found: top
      ? { text: top.claim, source: `${host(top.url)} · ${componentWord(top.component)} · weight ${top.weight}${forRows.length > 1 ? ` · ${plural(forRows.length - 1, 'more claim')} for` : ''}` }
      : { text: 'No claim supports the thesis yet.', source: `${plural(evidence.length, 'claim')} in this report` },
    against: attack
      ? { text: attack.attack, source: `Devil's advocate · ${verdictWord(attack.verdict)}${attacks.length > 1 ? ` · ${plural(attacks.length - 1, 'more objection')}` : ''}` }
      : worst
        ? { text: worst.claim, source: `${host(worst.url)} · ${componentWord(worst.component)} · weight ${worst.weight}${againstRows.length > 1 ? ` · ${plural(againstRows.length - 1, 'more claim')} against` : ''}` }
        : { text: (r.risks ?? [])[0] ?? 'No claim argues against it yet.', source: (r.risks ?? []).length ? 'The report\'s first risk' : `${plural(evidence.length, 'claim')} in this report` },
  });
  const v = out?.valuation ?? null;
  t.push({
    title: 'The value',
    found: { text: v?.market_implied || v?.value_measured_in || out?.what_market_misses || 'The report did not say what the market prices in.', source: v?.mechanism && !/^none$/i.test(v.mechanism) ? `Mechanism: ${v.mechanism}` : 'What the market prices in' },
    against: { text: v?.margin_of_safety || (r.unknowns ?? []).slice(0, 2).join('. ') || 'The report named no risk to the valuation.', source: v?.margin_of_safety ? 'What could break it' : 'Open questions' },
  });
  return t;
}
