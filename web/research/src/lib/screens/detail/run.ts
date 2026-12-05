/** The AI session page's derived view: the transcript lines and the headline, from GET /api/runs/{id} and its ledger. */
import type { RunDetail, RunLedger, ToolCall } from './api';
import type { TermLine } from './types';
import { stanceOf, weightOf, host, clockS, errorPlain, plural, duration, span } from './copy';
import { formatUsd } from '#lib/money';
import { INTERRUPTED, isInterrupted } from '#lib/copy/runs';

const str = (v: unknown) => (typeof v === 'string' ? v : v === undefined || v === null ? '' : JSON.stringify(v));
const clip = (s: string, n = 110) => (s.length > n ? `${s.slice(0, n - 3)}...` : s);

/** What a step did, in one line: the page it opened, the search it ran, the file it wrote, the command it ran. */
export function summary(c: ToolCall): string {
  const i = c.input ?? {};
  if (i.url) { const u = str(i.url).replace(/^https?:\/\//, ''); return clip(u, 90); }
  if (i.query) return clip(`"${str(i.query)}"`);
  if (i.file_path || i.path) return clip(str(i.file_path ?? i.path).split('/').slice(-2).join('/'));
  if (i.command) return clip(str(i.command).split('\n')[0]);
  if (i.pattern) return clip(`/${str(i.pattern)}/`);
  const keys = Object.keys(i);
  return keys.length ? clip(keys.map((k) => `${k}=${clip(str(i[k]), 30)}`).join(' ')) : '';
}

/** The run's cost: the cached run figure, else the ledger's sum, else null (not priced). */
export function costOf(d: RunDetail | undefined, l: RunLedger | null | undefined): string | null {
  const c = d?.run.cost_usd ?? l?.cost_usd ?? null;
  return c === null || c === undefined ? null : String(c);
}
/** The AI's own list-price estimate the SDK recorded for unpriced calls, when there is one. */
export function estimateOf(l: RunLedger | null | undefined): string | null {
  const vals = (l?.rows ?? []).map((r) => r.usage_raw?.sdk_total_cost_usd).filter((v): v is string | number => v !== undefined && v !== null);
  return vals.length ? vals.reduce<number>((s, v) => s + Number(v), 0).toFixed(8) : null;
}

export function lines(d: RunDetail, cost: string | null): TermLine[] {
  const out: TermLine[] = [{ key: 'start', kind: 'dim', text: `session started ${clockS(d.run.started_at)} UTC · ${d.run.model ?? 'model not recorded'} · instructions ${d.run.prompt_version ?? 'not known'}` }];
  for (const c of d.tool_calls) {
    out.push({ key: `t${c.id}`, kind: 'cmd', text: `> ${c.tool}${summary(c) ? ` ${summary(c)}` : ''}`, detail: JSON.stringify(c.input, null, 2), at: clockS(c.ts) });
  }
  for (const e of d.evidence) {
    const s = stanceOf(e);
    out.push({ key: `e${e.id}`, kind: s === 'for' ? 'ok' : 'warn', text: `+ claim ${s} · weight ${weightOf(e.reliability)} · ${host(e.source_url)}\n  ${e.claim}` });
  }
  if (d.run.status === 'done') {
    out.push({ key: 'end', kind: 'ok', text: `> finish · ${plural(d.evidence.length, 'claim')} · ${plural(d.tool_calls.length, 'action')} · ${cost === null ? 'not priced yet' : formatUsd(cost)}` });
  } else if (isInterrupted(d.run.status)) {
    out.push({ key: 'end', kind: 'warn', text: `! interrupted by a restart${d.run.turns ? ` after ${plural(d.run.turns, 'step')}` : ''}, picked up again` });
  } else if (d.run.status === 'failed' || d.run.error) {
    const e = errorPlain(d.run.error);
    out.push({ key: 'end', kind: 'err', text: `! stopped${d.run.turns ? ` after ${plural(d.run.turns, 'step')}` : ''}: ${e?.line ?? 'no reason recorded'}${e?.code ? ` (${e.code})` : ''}` });
  }
  return out;
}

export function headline(d: RunDetail, cost: string | null) {
  const r = d.run;
  const took = duration(span(r.started_at, r.finished_at ?? null));
  const n = `${plural(d.evidence.length, 'claim')} from ${plural(d.tool_calls.length, 'action')}`;
  if (r.status === 'done') return { head: `Finished in ${took}: ${n}.`, detail: cost === null ? 'Its cost is not priced yet.' : `It cost ${formatUsd(cost)}.` };
  if (r.status === 'running') return { head: `Working now: ${n} so far.`, detail: `Running for ${duration(Date.now() - Date.parse(r.started_at))}; new steps appear as they happen.` };
  if (isInterrupted(r.status)) return { head: `${INTERRUPTED}.`, detail: `${n}${r.finished_at ? `, ${took}` : ''}. Its job went back in line in its old place; ${cost === null ? 'nothing was priced' : `the ${formatUsd(cost)} spent so far is kept`}.` };
  const e = errorPlain(r.error);
  return { head: `Stopped${r.turns ? ` after ${plural(r.turns, 'step')}` : ''}: ${e?.line ?? 'no reason was recorded.'}`, detail: `${n}${r.finished_at ? `, ${took}` : ''}.` };
}
