/**
 * The research screens' ledes, built only from data (narration rule: no filler). Each returns the Lede's figure,
 * head and detail. Plain words (component-plain-language): assets, new finds, deep dives, AI sessions, claims,
 * evidence score, safety checks, quick screen. Totals come from /api/research/counts when the mandate serves it;
 * otherwise from the list itself, and a capped list says "latest".
 */
import type { ResearchCounts } from '#lib/api';
import { formatUsd } from '#lib/money';
import type { SubjectRow, CandidateRow, BundleRow, RunRow, ClaimRow } from './query';

export type LedeCopy = { kicker: string; figure: number | null; head: string; detail: string };
const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
const count = <T>(rows: T[], f: (r: T) => boolean) => rows.filter(f).length;
const round = (n: number) => (Number.isInteger(n) ? String(n) : String(Math.round(n)));

export function researchLede(rows: SubjectRow[], counts?: ResearchCounts | null): LedeCopy {
  const total = counts?.subjects ?? rows.length;
  const by = (s: string) => counts?.subjects_by_status?.[s] ?? count(rows, (r) => r.stage === s);
  const researched = by('researched');
  const leader = rows.filter((r) => r.score !== null).sort((a, b) => (b.score ?? 0) - (a.score ?? 0))[0];
  const fresh = by('candidate');
  const watching = by('watchlist');
  const head = `assets tracked. ${researched} researched${leader ? `; ${leader.name} leads at ${round(leader.score ?? 0)}` : ''}.`;
  const parts = [fresh ? `${plural(fresh, 'idea')} wait for an initial screen` : null, watching ? `${watching} on the watchlist` : null].filter(Boolean);
  return { kicker: 'Research', figure: total, head, detail: parts.length ? `${parts.join('; ')}.`.replace(/^./, (c) => c.toUpperCase()) : 'Nothing waits for an initial screen.' };
}

export function assetsLede(rows: SubjectRow[], counts?: ResearchCounts | null): LedeCopy {
  const total = counts?.subjects ?? rows.length;
  const kinds = new Map<string, number>();
  for (const r of rows) kinds.set(r.kind, (kinds.get(r.kind) ?? 0) + 1);
  const top = [...kinds.entries()].sort((a, b) => b[1] - a[1]).slice(0, 3);
  const names: Record<string, string> = { protocol: 'protocols', coin: 'coins', stock: 'stocks', token: 'tokens' };
  const scored = count(rows, (r) => r.score !== null);
  return {
    kicker: 'All assets', figure: total, head: `assets, ${top.map(([k, n]) => `${n} ${names[k] ?? k}`).join(', ')}.`,
    detail: `${scored} have an evidence strength; ${total - scored} have not been researched yet.`,
  };
}

export function candidatesLede(rows: CandidateRow[], counts?: ResearchCounts | null): LedeCopy {
  const by = (s: string) => counts?.candidates_by_status?.[s] ?? count(rows, (r) => r.status === s);
  const total = counts?.candidates ?? rows.length;
  const capped = !counts && rows.length >= 200;
  const passed = by('gated') + by('scouted') + by('picked');
  const dropped = by('dropped');
  return {
    kicker: capped ? 'Ideas, latest 200' : 'Ideas', figure: total,
    head: `${capped ? 'latest ideas' : 'ideas'}. ${passed} passed the safety checks.`,
    detail: `${by('picked')} ${by('picked') === 1 ? 'was' : 'were'} picked for a deep dive and ${by('gated')} wait for an initial screen; ${dropped} failed a check.`,
  };
}

export function bundlesLede(rows: BundleRow[]): LedeCopy {
  const failed = count(rows, (r) => r.status === 'failed');
  const done = count(rows, (r) => r.status === 'done');
  const waiting = count(rows, (r) => r.status === 'waiting');
  const running = count(rows, (r) => r.status === 'running' || r.status === 'queued');
  const spent = rows.reduce((a, r) => a + (r.cost ?? 0), 0);
  const head = `deep dives. ${failed} failed, ${done} finished${running ? `, ${running} running` : ''}.`;
  const bits = [waiting ? `${waiting} ${waiting === 1 ? 'waits' : 'wait'} on you.` : null, `Spent ${formatUsd(spent)} in all.`].filter(Boolean);
  return { kicker: 'Deep dives', figure: rows.length, head, detail: bits.join(' ') };
}

export function runsLede(rows: RunRow[], counts?: ResearchCounts | null): LedeCopy {
  const capped = !counts && rows.length >= 50;
  const ai = count(rows, (r) => r.kind === 'ai');
  const code = rows.length - ai;
  const failed = count(rows, (r) => r.status === 'failed');
  const claims = rows.reduce((a, r) => a + (r.claims ?? 0), 0);
  const spent = rows.reduce((a, r) => a + (r.cost ?? 0), 0);
  const priced = rows.some((r) => r.cost !== null);
  return {
    kicker: capped ? 'AI sessions, latest 50' : 'AI sessions', figure: rows.length,
    head: `${capped ? 'latest sessions' : 'sessions'}. ${ai} used an AI.`,
    detail: `${code} were safety checks run as code; ${failed} failed. They added ${plural(claims, 'claim')}${priced ? ` for ${formatUsd(spent)}` : ''}.`,
  };
}

export function evidenceLede(rows: ClaimRow[], counts?: ResearchCounts | null): LedeCopy {
  const total = counts?.evidence ?? rows.length;
  const capped = !counts && rows.length >= 200;
  const pro = counts?.evidence_for ?? count(rows, (r) => r.stance === 'for');
  const direct = counts?.evidence_by_reliability?.primary ?? count(rows, (r) => r.reliability === 'primary');
  const by = new Map<string, number>();
  for (const r of rows) by.set(r.asset, (by.get(r.asset) ?? 0) + 1);
  const top = [...by.entries()].sort((a, b) => b[1] - a[1])[0];
  return {
    kicker: capped ? 'Claims, latest 200' : 'Claims', figure: total,
    head: `${capped ? 'latest claims' : 'claims'}. ${pro} for, ${total - pro} against.`,
    detail: `${direct} come straight from direct data.${top ? ` Most are about ${top[0]} (${top[1]}).` : ''}`,
  };
}
