/**
 * The Activity stage's model: one AI session as terminal lines (start, each real tool call, the end), the tool
 * verbs in plain words, and the caption under the stage, written from the session's own figures.
 */
import type { ActivitySession, RecentSession, RunDetail, ToolCall } from '#lib/api';
import { elapsed, kindWord, capFirst } from './copy';
import { INTERRUPTED, isInterrupted } from '#lib/copy/runs';

/** A stage tab: a running or a recent session, in one shape. */
export type StageSession = {
  id: string; runId: string | null; live: boolean; who: string; subject: string; status: string; model: string; provider: string;
  startedAt: string; finishedAt: string | null; steps: number; actions: number; costUsd: string; unpriced: number;
  cause?: string; fix?: string; raw?: string; bundleId?: string; lastTool?: string;
  /** Identical sessions folded into this tab (same who, subject, outcome and cause): this one is the newest. */
  repeats?: number; firstAt?: string;
};

/** Fold repeated identical sessions (a quick screen failing every 20 minutes) into one tab with a count. */
export function foldRepeats(list: StageSession[]): StageSession[] {
  const out: StageSession[] = [];
  const seen = new Map<string, StageSession>();
  for (const x of list) {
    if (x.live || x.actions > 0) { out.push(x); continue; }
    const k = `${x.who}|${x.subject}|${x.status}|${x.cause ?? ''}`;
    const head = seen.get(k);
    if (head) { head.repeats = (head.repeats ?? 1) + 1; head.firstAt = x.startedAt; continue; }
    const copy = { ...x, repeats: 1 };
    seen.set(k, copy);
    out.push(copy);
  }
  return out;
}

export const fromRunning = (s: ActivitySession): StageSession => ({
  id: `run:${s.job_id}`, runId: s.run_id ?? null, live: true, who: s.role ? roleWho(s.role, s.kind) : capFirst(kindWord(s.kind)), subject: s.subject,
  status: 'running', model: s.model ?? '', provider: s.provider ?? '', startedAt: s.started_at, finishedAt: null, steps: s.steps, actions: s.actions,
  costUsd: s.cost_usd, unpriced: s.unpriced, bundleId: s.bundle_id, lastTool: s.last_tool,
});
export const fromRecent = (s: RecentSession): StageSession => ({
  id: `past:${s.run_id}`, runId: s.run_id, live: false, who: s.who, subject: s.subject, status: s.status, model: s.model, provider: s.provider ?? '',
  startedAt: s.started_at, finishedAt: s.finished_at ?? null, steps: s.steps, actions: s.actions, costUsd: s.cost_usd, unpriced: s.unpriced,
  cause: s.cause, fix: s.fix, raw: s.raw, bundleId: s.bundle_id,
});

const ROLES: Record<string, string> = { project: 'Project researcher', social: 'Social media researcher', narrative: 'Market story researcher', onchain: 'Wallet data researcher', contrarian: "Devil's advocate", synthesis: 'Final review' };
export const roleWho = (role: string, kind: string) => ROLES[role] ?? capFirst(kindWord(kind));

/** Tool names as plain verbs (component-plain-language: "tool calls" are actions). */
const VERBS: Record<string, [string, string]> = {
  WebFetch: ['Read a web page', 'read {n} web pages'], WebSearch: ['Searched the web', 'searched the web {n} times'], Write: ['Wrote notes', 'wrote notes {n} times'],
  Read: ['Read a file', 'read {n} files'], Edit: ['Edited notes', 'edited notes {n} times'], Bash: ['Ran a command', 'ran {n} commands'], Grep: ['Searched its files', 'searched its files {n} times'],
  Glob: ['Listed files', 'listed files {n} times'], ToolSearch: ['Loaded its tools', 'loaded tools {n} times'], StructuredOutput: ['Handed in the result', 'handed in a result {n} times'],
  Task: ['Asked a helper', 'asked a helper {n} times'], TodoWrite: ['Updated its plan', 'updated its plan {n} times'],
  fetch: ['Read a web page', 'read {n} web pages'], web_fetch: ['Read a web page', 'read {n} web pages'], search: ['Searched the web', 'searched the web {n} times'],
  web_search: ['Searched the web', 'searched the web {n} times'], workspace_write: ['Wrote notes', 'wrote notes {n} times'], workspace_read: ['Read its notes', 'read its notes {n} times'],
  submit: ['Handed in the result', 'handed in a result {n} times'], final_answer: ['Handed in the result', 'handed in a result {n} times'],
};
export const toolVerb = (tool: string) => VERBS[tool]?.[0] ?? capFirst(tool.replace(/_/g, ' '));

/** The one argument worth printing beside a verb: a URL's host and path, a query, a file, a first line. */
export function toolArg(input: unknown): string {
  if (!input || typeof input !== 'object') return typeof input === 'string' ? input.slice(0, 120) : '';
  const o = input as Record<string, unknown>;
  const s = (k: string) => (typeof o[k] === 'string' ? (o[k] as string) : '');
  if (s('url')) { try { const u = new URL(s('url')); return `${u.host}${u.pathname === '/' ? '' : u.pathname}`.slice(0, 120); } catch { return s('url').slice(0, 120); } }
  if (s('query')) return s('query').replace(/^select:/, '').slice(0, 120);
  if (s('file_path')) return s('file_path').split('/').slice(-2).join('/');
  if (s('command')) return s('command').slice(0, 120);
  if (s('content')) return s('content').split('\n').find((l) => l.trim())?.replace(/^#+\s*/, '').slice(0, 120) ?? '';
  if (Array.isArray(o.claims)) return `${o.claims.length} claims`;
  const first = Object.values(o).find((v) => typeof v === 'string') as string | undefined;
  return first?.slice(0, 120) ?? '';
}

export type TermLine = { key: string; at: string; kind: 'start' | 'tool' | 'end'; verb: string; arg: string; tone?: 'ok' | 'bad'; call?: ToolCall };

export function sessionLines(s: StageSession, d: RunDetail | undefined): TermLine[] {
  const out: TermLine[] = [{ key: 'start', at: s.startedAt, kind: 'start', verb: 'Started', arg: [s.model, s.subject ? `on ${s.subject}` : ''].filter(Boolean).join(' ') }];
  for (const c of d?.tool_calls ?? []) out.push({ key: `c${c.id}`, at: c.ts, kind: 'tool', verb: toolVerb(c.tool), arg: toolArg(c.input), call: c });
  if (!s.live && s.finishedAt) {
    const dur = elapsed(Date.parse(s.finishedAt) - Date.parse(s.startedAt));
    out.push(s.status === 'done'
      ? { key: 'end', at: s.finishedAt, kind: 'end', verb: 'Finished', arg: `in ${dur}`, tone: 'ok' }
      : isInterrupted(s.status)
        ? { key: 'end', at: s.finishedAt, kind: 'end', verb: 'Interrupted', arg: `by a restart after ${dur}, picked up again` }
        : { key: 'end', at: s.finishedAt, kind: 'end', verb: 'Stopped', arg: s.cause ?? `after ${dur}`, tone: 'bad' });
  }
  return out;
}

/** "read 6 web pages, searched the web 2 times and handed in the result" */
function actionSummary(calls: ToolCall[]): string {
  const by = new Map<string, number>();
  for (const c of calls) if (c.tool !== 'ToolSearch') by.set(c.tool, (by.get(c.tool) ?? 0) + 1);
  const parts = [...by.entries()].sort((a, b) => b[1] - a[1]).slice(0, 3).map(([t, n]) => (n === 1 ? toolVerb(t).toLowerCase() : (VERBS[t]?.[1] ?? `${t} {n} times`).replace('{n}', String(n))));
  if (parts.length < 2) return parts.join('');
  return `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}`;
}

/** The caption under the stage, in its own voice, from the session's figures. */
export function caption(s: StageSession, d: RunDetail | undefined, now: number): string {
  const who = s.subject ? `${s.who} on ${s.subject}` : s.who;
  const calls = d?.tool_calls ?? [];
  if (s.live) {
    const last = calls.at(-1);
    return last ? `${who} has taken ${calls.length} ${calls.length === 1 ? 'action' : 'actions'} in ${elapsed(now - Date.parse(s.startedAt))}; just now it ${toolVerb(last.tool).toLowerCase()}.` : `${who} started ${elapsed(now - Date.parse(s.startedAt))} ago and has not acted yet.`;
  }
  const dur = s.finishedAt ? elapsed(Date.parse(s.finishedAt) - Date.parse(s.startedAt)) : '';
  if (s.status === 'done') return calls.length ? `${who} ${actionSummary(calls)} in ${dur}.` : `${who} finished in ${dur} without taking an action.`;
  if (isInterrupted(s.status)) return `${who}: ${INTERRUPTED.toLowerCase()} after ${calls.length ? `${calls.length} ${calls.length === 1 ? 'action' : 'actions'}` : dur}. Its job is back in line; nothing to do.`;
  const why = s.cause ? (/^(Anthropic|DeepSeek|Gemini)/.test(s.cause) ? s.cause : s.cause.charAt(0).toLowerCase() + s.cause.slice(1)) : 'it stopped with an error';
  const what = calls.length ? `after ${calls.length} ${calls.length === 1 ? 'action' : 'actions'}` : 'before taking an action';
  const again = (s.repeats ?? 1) > 1 ? ` It has stopped the same way ${s.repeats} times since ${s.firstAt ? new Date(s.firstAt).toISOString().slice(11, 16) : 'not known'}.` : '';
  return `${who} stopped ${what}: ${why}.${again}`;
}

export const pretty = (v: unknown) => { try { const t = JSON.stringify(v, null, 2) ?? ''; return t.length > 2400 ? `${t.slice(0, 2400)}\n...` : t; } catch { return String(v); } };

const COMPANY: Record<string, string> = { anthropic: 'Anthropic', deepseek: 'DeepSeek', google: 'Gemini', gemini: 'Gemini' };
export const companyName = (p: string) => COMPANY[p.toLowerCase()] ?? capFirst(p);
