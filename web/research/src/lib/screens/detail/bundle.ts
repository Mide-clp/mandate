/** The Deep dive page's derived view: the role strip, the session rows, the timeline and the headline, from GET /api/bundles/{id}. */
// Limits, AI names, tries and what a deep dive spent are shown to admin wallets only; everyone else reads who
// researched, how far each got and how many claims each found.
import { who } from '#lib/mandate/me.svelte';
import type { BundleDetail, BundleRole, BundleRun, RoleStage } from './api';
import type { Step, StepState } from './types';
import { roleShortWord, roleWord, providerWord, duration, span, clock, when, errorPlain, plural, callShort, chanceText, scoreText, verdictWord, uncap, cap, defaultBenchmark } from './copy';
import { formatUsd } from '#lib/money';
import { runStatusWord, researcherWord } from '#lib/copy/runs';

/** A coin's roles, for a core that predates the roles registry (no plan in the answer). */
export const ROLES = ['project', 'social', 'narrative', 'onchain', 'contrarian', 'synthesis'];
const byStart = (a: BundleRun, b: BundleRun) => Date.parse(a.started_at) - Date.parse(b.started_at);
export const costText = (v: number | string | null | undefined) => (v === null || v === undefined ? 'not priced' : formatUsd(v));
const runState = (s: string): StepState => (s === 'done' ? 'done' : s === 'failed' || s === 'cancelled' ? 'failed' : s === 'running' ? 'running' : 'queued');
const keyOf = (r: BundleRun) => r.role ?? 'researcher';
const groupOf = (s: RoleStage): Step['group'] => (s === 'challenge' ? 'advocate' : s === 'review' ? 'review' : 'research');
/** An older core's guess at a stage from the key; the core's plan decides it otherwise. */
const guessStage = (role: string): RoleStage => (/^contrarian/.test(role) ? 'challenge' : /^synthesis/.test(role) ? 'review' : 'research');

/**
 * The roles this bundle's kind runs, in order: the core's plan (its roles registry), so a stock shows its seven and a
 * coin its six. An older core sends no plan: the coin's roles, with any other role that ran among the researchers.
 */
export function plan(d: BundleDetail): BundleRole[] {
  if (d.plan?.length) return d.plan;
  const extra = [...new Set(d.runs.map(keyOf))].filter((r) => !ROLES.includes(r));
  const keys = [...ROLES.slice(0, 4), ...extra, ...ROLES.slice(4)];
  return keys.map((role) => ({ role, agent: role, market: 'crypto', stage: guessStage(role), by: 'ai', label: roleWord(role), short: roleShortWord(role) }));
}
export const roles = (d: BundleDetail): string[] => plan(d).map((r) => r.role);
const roleOf = (d: BundleDetail, key: string) => plan(d).find((r) => r.role === key);
/** A role's short name: the core's words, else the console's. */
export const shortName = (d: BundleDetail, key: string | null | undefined) => roleOf(d, key ?? 'researcher')?.short ?? roleShortWord(key);
export const longName = (d: BundleDetail, key: string | null | undefined) => roleOf(d, key ?? 'researcher')?.label ?? roleWord(key);
/** A run's stage: the core's, else the plan's, else a guess from the key. */
export const stageOf = (d: BundleDetail, r: BundleRun): RoleStage => r.stage ?? roleOf(d, keyOf(r))?.stage ?? guessStage(keyOf(r));
const byCode = (d: BundleDetail, r: BundleRun) => r.by === 'code' || roleOf(d, keyOf(r))?.by === 'code' || r.provider === 'code' || r.loop === 'code';

export function steps(d: BundleDetail): Step[] {
  const over = d.bundle.status === 'done' || d.bundle.status === 'failed';
  return plan(d).map((p) => {
    const tries = d.runs.filter((r) => keyOf(r) === p.role).sort(byStart);
    const last = tries.at(-1);
    const base = { role: p.role, label: p.short, group: groupOf(p.stage) };
    if (!last && !who.admin) return { ...base, state: over ? 'skipped' : 'queued', word: over ? 'Did not take part' : 'Not started yet', line: '' };
    if (!last) return { ...base, state: over ? 'skipped' : 'queued', word: over ? 'Not run' : 'Waiting', line: over ? 'stopped before this' : 'not started' };
    const st = runState(last.status);
    if (!who.admin) return { ...base, state: st, word: researcherWord(last.status), line: st === 'done' ? plural(last.evidence_rows, 'claim') : st === 'running' ? `started ${clock(last.started_at)}` : '' };
    const n = tries.length > 1 ? `, ${tries.length} tries` : '';
    const word = st === 'done' ? `Done${n}` : st === 'failed' ? `Failed${n}` : st === 'running' ? 'Working now' : last.status === 'interrupted' ? 'Interrupted, picked up again' : 'Waiting';
    // a step done in code costs nothing and has no AI: its line says so, and what it lacked
    const line = st === 'running' ? `started ${clock(last.started_at)}`
      : p.by === 'code' ? (last.error ? 'in code · no prices' : `in code · ${plural(last.evidence_rows, 'claim')}`)
      : `${duration(span(last.started_at, last.finished_at))} · ${costText(last.cost_usd)}`;
    return { ...base, state: st, word, line, href: `/research/admin/runs/${last.id}` };
  });
}

export function sessions(d: BundleDetail) {
  const order = roles(d);
  const all = [...d.runs].sort((a, b) => order.indexOf(keyOf(a)) - order.indexOf(keyOf(b)) || byStart(a, b)).map((r) => {
    const code = byCode(d, r);
    return {
      ...r, roleName: longName(d, r.role), providerName: code ? (who.admin ? 'Computed in code' : 'From price data') : who.admin ? providerWord(r.provider) : '', took: duration(span(r.started_at, r.finished_at ?? null)), cost: costText(r.cost_usd),
      try: d.runs.filter((x) => x.role === r.role).sort(byStart).findIndex((x) => x.id === r.id) + 1,
      // a step in code names no model; its error is a note on what it lacked, not an AI failure
      code, model: code ? 'no AI' : r.model, note: who.admin && code && r.error ? errorPlain(r.error)?.line ?? r.error : null, error: code ? null : r.error,
    };
  });
  // everyone but an admin wallet reads one row a researcher: its latest
  return who.admin ? all : all.filter((r, i) => !all.slice(i + 1).some((x) => (x.role ?? 'researcher') === (r.role ?? 'researcher')));
}

/** The yardstick the call is measured against: the report's own, else SPY for a stock and BTC for a coin. */
export const benchmarkOf = (d: BundleDetail) => d.report?.benchmark || defaultBenchmark(d.bundle.market === 'equity' ? 'stock' : null);

/** The headline and its detail line, from the bundle's own fields. */
export function headline(d: BundleDetail, subject: string) {
  const st = steps(d);
  const done = st.filter((s) => s.state === 'done').length;
  const b = d.bundle;
  const ran = b.finished_at ? `ran ${duration(span(b.started_at, b.finished_at))}` : `running for ${duration(Date.now() - Date.parse(b.started_at))}`;
  const spent = b.cost_usd === null || b.cost_usd === undefined ? 'Cost not priced yet' : who.admin ? `${formatUsd(b.cost_usd)} of a ${b.budget_usd ? formatUsd(b.budget_usd) : 'not known'} budget` : `${formatUsd(b.cost_usd)} spent`;
  const objections = d.attacks.length ? `${plural(d.attacks.length, 'objection')} in the case against` : who.admin ? 'no objections recorded' : 'no objections raised';
  let head: string;
  if (!who.admin) {
    if (b.status === 'done' && d.report) head = `Finished: evidence strength ${scoreText(d.report.score_total)}, ${uncap(callShort(d.report.direction, benchmarkOf(d)))}, confidence ${chanceText(d.report.confidence)}.`;
    else if (b.status === 'done') head = `This research ended without a report on ${subject}.`;
    else if (b.status === 'failed') head = 'This research did not finish.';
    else if (b.status === 'waiting') head = `Research on ${subject} is on hold and will carry on by itself.`;
    else { const now = st.filter((s) => s.state === 'running').map((s) => s.label.toLowerCase()); head = now.length ? `In progress: ${now.join(', ')}.` : 'Not started yet.'; }
    const time = b.finished_at ? `took ${duration(span(b.started_at, b.finished_at))}` : `started ${when(b.started_at)}`;
    return { kicker: `${done} of ${plural(st.length, 'researcher')} ${st.length === 1 ? 'has' : 'have'} finished`, figure: `${done}/${st.length}`, head, detail: `${cap(time)} · ${objections}.` };
  }
  if (b.status === 'done' && d.report) head = `Finished: evidence strength ${scoreText(d.report.score_total)}, ${uncap(callShort(d.report.direction, benchmarkOf(d)))}, confidence ${chanceText(d.report.confidence)}.`;
  else if (b.status === 'done') head = `Finished without a report on ${subject}.`;
  else if (b.status === 'failed') { const e = errorPlain(b.error); head = `Stopped${e ? `: ${e.line}` : '.'}`; }
  else if (b.status === 'waiting') head = `Waiting: ${errorPlain(b.error)?.line ?? 'every AI it may use is paused or busy.'}`;
  else { const now = st.filter((s) => s.state === 'running').map((s) => s.label.toLowerCase()); head = now.length ? `Working now: ${now.join(', ')}.` : 'Starting.'; }
  return { kicker: 'Deep dive · researchers done', figure: `${done}/${st.length}`, head, detail: `${spent} · ${ran} · ${objections}.` };
}

/** The counts under the flow: the core's summary, else counted here by stage (every market's researchers). */
export function summary(d: BundleDetail) {
  if (d.summary) return d.summary;
  const research = d.runs.filter((r) => stageOf(d, r) === 'research');
  const ai = research.filter((r) => !byCode(d, r));
  return {
    researchers: new Set(ai.map(keyOf)).size, claims: ai.reduce((n, r) => n + r.evidence_rows, 0),
    code_claims: research.filter((r) => byCode(d, r)).reduce((n, r) => n + r.evidence_rows, 0),
    objections: d.attacks.length, failed_tries: d.runs.filter((r) => r.status === 'failed').length,
  };
}
export function caption(d: BundleDetail) {
  const s = summary(d);
  return `${plural(s.researchers, 'researcher')} wrote ${plural(s.claims, 'claim')}${s.code_claims ? `, technicals added ${plural(s.code_claims, 'claim')}` : ''}`
    + `${s.objections ? ` and the case against raised ${plural(s.objections, 'objection')}` : ''}${s.failed_tries && who.admin ? `; ${plural(s.failed_tries, 'try', 'tries')} failed` : ''}.`;
}

export function timeline(d: BundleDetail) {
  const out: { key: string; at: string; name: string; line: string }[] = [{ key: 'start', at: d.bundle.started_at, name: 'Started', line: who.admin ? `budget ${d.bundle.budget_usd ? formatUsd(d.bundle.budget_usd) : 'not known'}` : '' }];
  const runs = [...d.runs].sort(byStart);
  for (const [i, r] of runs.entries()) {
    if (!r.finished_at) continue;
    if (!who.admin) {
      // one line a researcher (its latest), with its claims and nothing about how it was done
      if (runs.slice(i + 1).some((x) => keyOf(x) === keyOf(r))) continue;
      out.push({ key: r.id, at: r.finished_at, name: `${shortName(d, r.role)} ${r.status === 'done' ? 'finished' : 'did not finish'}`, line: r.status === 'done' ? plural(r.evidence_rows, 'claim') : '' });
      continue;
    }
    const name = `${shortName(d, r.role)} ${r.status === 'done' ? 'finished' : r.status === 'failed' ? 'failed' : runStatusWord(r.status).toLowerCase()}`;
    const line = byCode(d, r)
      ? `${plural(r.evidence_rows, 'claim')} · in code, no AI${r.error ? ` · ${errorPlain(r.error)?.line ?? r.error}` : ''}`
      : `${plural(r.evidence_rows, 'claim')} · ${plural(r.tool_calls, 'action')} · ${costText(r.cost_usd)}`;
    out.push({ key: r.id, at: r.finished_at, name, line });
  }
  if (d.bundle.finished_at && !who.admin) out.push({ key: 'end', at: d.bundle.finished_at, name: d.bundle.status === 'done' ? 'Finished' : d.bundle.status === 'waiting' ? 'On hold' : 'Did not finish', line: d.report ? `evidence strength ${scoreText(d.report.score_total)}` : '' });
  else if (d.bundle.finished_at) out.push({ key: 'end', at: d.bundle.finished_at, name: d.bundle.status === 'done' ? 'Finished' : d.bundle.status === 'waiting' ? 'Waiting' : 'Stopped', line: errorPlain(d.bundle.error)?.line ?? (d.report ? `evidence strength ${scoreText(d.report.score_total)}` : 'no report') });
  return out.sort((a, b) => Date.parse(a.at) - Date.parse(b.at)).map((e) => ({ ...e, when: when(e.at) }));
}

/** "project-3" reads "Project claim 3". */
export const claimName = (id: string) => { const m = id.match(/^([a-z_]+)-(\d+)$/); return m ? (m[1] === 'scout' || m[1] === 'gate' ? `claim ${m[2]}` : `${roleShortWord(m[1])} claim ${m[2]}`) : id; };
export { verdictWord };
