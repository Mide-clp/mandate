/**
 * Plain-language words for Money and Settings (component-plain-language, approved by the operator 11 Oct 2026).
 * The ledger keeps its exact status strings and kind names; these maps are the only place the screen turns them
 * into the operator's words. Company and model names stay exact (the plain-language "Not for" list).
 */
import type { PolicyProvider, Provider, ReconRow } from '#lib/api';
import { serviceName } from '#lib/copy/providers';
import { jobWord } from '#lib/copy/jobs';

export const service = (p: string | null | undefined) => serviceName(p);

/** Job kinds in the operator's words: the one map lives in lib/copy/jobs (Activity reads the same). */
export const job = jobWord;

/** Policy tasks (worker/config/models.yaml keys) in the operator's words, with the one line each does. */
export const TASK: Record<string, [string, string]> = {
  agent_research: ['Deep dive researchers', 'The four researchers that gather sourced evidence on a coin.'],
  contrarian: ["Devil's advocate", 'Argues against the research and looks for its weak points.'],
  classify: ['Quick screen', 'A cheap first read that decides whether a coin earns a deep dive.'],
  extract: ['Pulling out facts', 'Turns pages the researchers read into short, sourced facts.'],
  grounded_search: ['Web search', 'Searches the web with sources attached; only Gemini offers it.'],
  compile: ['Final review', 'Weighs every finding and writes the rating and the evidence strength.'],
};
export const task = (t: string): [string, string] => TASK[t] ?? [t.replace(/_/g, ' ').replace(/^\w/, (c) => c.toUpperCase()), 'A job the worker runs on its own.'];

export const TIER: Record<string, [string, string]> = {
  cheap: ['Cheap', 'Always tried.'],
  standard: ['Standard', 'Tried while more than a fifth of the daily budget is left.'],
  deep: ['Deep', 'Tried only while more than half of the daily budget is left.'],
};
export const tier = (t: string): [string, string] => TIER[t] ?? [t, ''];

/** Model ids as people say them: claude-sonnet-5-5 is Claude Sonnet 5.5, deepseek-v4-pro is DeepSeek V4 Pro. */
export function modelName(m: string | null | undefined): string {
  if (!m || /^(none|null)$/i.test(m)) return 'n/a';
  if (m.startsWith('code:')) return 'No AI (rules)';
  const parts = m.replace(/^[\w.]+\//, '').toLowerCase().split('-');
  const out: string[] = [];
  for (let i = 0; i < parts.length; i++) {
    const p = parts[i];
    const next = parts[i + 1];
    if (/^\d+$/.test(p) && next && /^\d+$/.test(next)) { out.push(`${p}.${next}`); i++; continue; }
    if (p === 'deepseek') out.push('DeepSeek');
    else if (/^v\d/.test(p)) out.push(p.toUpperCase());
    else out.push(p.charAt(0).toUpperCase() + p.slice(1));
  }
  return out.join(' ');
}

/** The five bill check words (cost ledger statuses, plain language) with the glyph and hue the colour skill fixes. */
export type BillWord = { word: string; tone: 'success' | 'muted' | 'warning' | 'danger'; glyph: 'check' | 'clock' | 'triangle-alert' | 'file-x' | 'circle-help' };
export function billWord(r: Pick<ReconRow, 'status' | 'inbox' | 'unpriced_calls'>, money: (s: string) => string): BillWord {
  const s = r.status;
  if (s === 'Matched') return { word: 'Matches the bill', tone: 'success', glyph: 'check' };
  if (s === 'Provider pending') return { word: 'Bill not in yet', tone: 'muted', glyph: 'clock' };
  if (s === 'No provider report') return { word: 'No bill available', tone: 'muted', glyph: 'file-x' };
  if (s === 'Unpriced') return { word: 'No price yet', tone: 'warning', glyph: 'circle-help' };
  if (s.startsWith('Off by ')) return { word: `Differs by ${money(s.slice(7).replace(/^\$/, ''))}`, tone: r.inbox ? 'danger' : 'warning', glyph: 'triangle-alert' };
  return { word: s, tone: 'muted', glyph: 'circle-help' };
}

/** How each AI service's bill is fetched, in plain words (method notes from the ledger, rewritten). */
export function methodWords(method: string, note: string): string {
  if (method === 'balance_drift') return note.replace(/^balance-derived, sampled/, 'Balance read at');
  if (method === 'cost_report') return 'Cost report, about 5 min behind';
  if (method === 'manual') return 'Pasted by you';
  return note;
}

/** Why an AI service is unusable, as cause and fix (plain-language rule 6); the raw reason stays for the hover. */
export function serviceState(p: Pick<Provider, 'reason' | 'usable' | 'cooldown_until' | 'available'> | Pick<PolicyProvider, 'reason' | 'usable' | 'cooldown_until' | 'available'>): { word: string; tone: 'success' | 'warning' | 'danger'; credit: boolean } {
  const r = (p.reason ?? '').toLowerCase();
  const avail = p.available;
  // A credit error keeps the service out of credit after its pause ends: the next try fails the same way.
  if (!avail && /credit|insufficient|balance|402|billing|quota/.test(r)) return { word: 'Out of credit', tone: 'danger', credit: true };
  if (p.usable) return { word: 'Working', tone: 'success', credit: false };
  if (/401|403|invalid api key|unauthor|permission/.test(r)) return { word: 'Key rejected', tone: 'danger', credit: false };
  if (/429|rate.?limit|too many/.test(r)) return { word: 'Too many requests', tone: 'warning', credit: false };
  if (/529|overload/.test(r)) return { word: 'Overloaded', tone: 'warning', credit: false };
  return { word: 'Paused', tone: 'warning', credit: false };
}

/** Where each company takes a top up (public billing pages). */
export const TOP_UP: Record<string, string> = {
  anthropic: 'https://console.anthropic.com/settings/billing',
  deepseek: 'https://platform.deepseek.com/top_up',
  google: 'https://aistudio.google.com/usage',
};

/** "Anthropic", "Anthropic and DeepSeek", "Anthropic, DeepSeek and Gemini". */
export const andList = (xs: string[]) => (xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);

/** Share of a budget as a plain percent: 0.0031 is "0.3%", 0.42 is "42%" (one decimal under 10 percent). */
export function share(x: number): string {
  if (!Number.isFinite(x) || x <= 0) return '0%';
  const p = x * 100;
  if (p < 10) { const t = Math.round(p * 10); return `${Math.trunc(t / 10)}.${t % 10}%`; }
  return `${Math.round(p)}%`;
}

/** Is today's spending on budget, in the operator's words, with the tone the colour skill pairs it with. The tiers
 * follow the worker rule: deep jobs need half the day left, standard ones a fifth. */
export function budgetVerdict(spent: number, budget: number, tiers = { deep: 0.5, standard: 0.2 }): { word: string; line: string; tone: 'success' | 'warning' | 'danger' } {
  if (!(budget > 0)) return { word: 'No budget set', line: 'No daily budget is set, so nothing holds the spending back.', tone: 'warning' };
  const used = spent / budget;
  const left = 1 - used;
  if (left <= 0) return { word: 'Budget spent', line: 'Today\'s budget is spent; AI work waits until 00:00 UTC.', tone: 'danger' };
  if (left < tiers.standard) return { word: 'Nearly spent', line: `${share(used)} of today's budget is used; only cheap jobs still run.`, tone: 'warning' };
  if (left < tiers.deep) return { word: 'On budget', line: `${share(used)} of today's budget is used; deep jobs now wait for tomorrow.`, tone: 'warning' };
  return { word: 'On budget', line: `${share(used)} of today's budget is used; every kind of job can still run.`, tone: 'success' };
}
