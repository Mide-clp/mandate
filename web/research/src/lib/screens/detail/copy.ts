/**
 * Plain words for the detail pages. Internal enums stay in code; these are what the
 * user reads. Formatting helpers live here too so the three pages print times, chances and calls the same way.
 */
import { serviceName } from '#lib/copy/providers';
import { INTERRUPTED } from '#lib/copy/runs';
import { who as me } from '#lib/mandate/me.svelte';

/** Stage words: the one map lives in lib/copy/stages (the lozenge and the tables read the same). */
export { STAGES, stageWord } from '#lib/copy/stages';

// The deep dive page names roles from the core's roles registry (GET /api/bundles/{id} plan and run labels); these
// maps are the same words for the pages that only have a role key (a session, the activity rows), a stock's included.
const role: Record<string, string> = {
  project: 'Project researcher', social: 'Social media researcher', narrative: 'Market story researcher', onchain: 'Wallet data researcher',
  contrarian: 'The case against', synthesis: 'Final review', scout: 'Quick screen', gate: 'Safety checks', researcher: 'Researcher',
  business: 'Business researcher', fundamentals: 'Fundamentals analyst', ownership: 'Ownership researcher', news: 'News researcher',
  technicals: 'Technicals', contrarian_equity: 'The case against', synthesis_equity: 'Final review',
};
const roleShort: Record<string, string> = {
  project: 'Project', social: 'Social media', narrative: 'Market story', onchain: 'Wallet data', contrarian: 'The case against', synthesis: 'Final review',
  scout: 'Quick screen', gate: 'Safety checks', researcher: 'Researcher',
  business: 'Business', fundamentals: 'Fundamentals', ownership: 'Ownership', news: 'News', technicals: 'Technicals',
  contrarian_equity: 'The case against', synthesis_equity: 'Final review',
};
export const roleWord = (r: string | null | undefined) => (r ? role[r] ?? cap(r.replace(/_/g, ' ')) : 'AI session');
export const roleShortWord = (r: string | null | undefined) => (r ? roleShort[r] ?? cap(r.replace(/_/g, ' ')) : 'AI session');
/** The role from an instructions version such as "project-v1+9716f50a" or "researcher-v4". */
export const roleOf = (version: string | null | undefined) => (version ? version.split(/-v\d/)[0] : null);

const component: Record<string, string> = {
  project_quality: 'Project quality', traction: 'Real usage', team: 'Team', development: 'Development', tokenomics: 'Token supply',
  liquidity: 'Liquidity', onchain: 'Wallet data', social: 'Social media', attention: 'Attention', narrative: 'Market story',
  mispricing: 'Price gap', risk: 'Risks',
};
export const componentWord = (c: string | null | undefined) => (c ? component[c] ?? cap(c.replace(/_/g, ' ')) : 'Other');

const reliability: Record<string, string> = {
  primary: 'Direct data', secondary: 'Reported by others', official: 'From the project itself', social: 'Social media', unknown: 'Unverified',
};
export const reliabilityWord = (r: string | null | undefined) => reliability[r ?? 'unknown'] ?? 'Unverified';
/** The scorer's weight per source (core/internal/scoring Weights), out of 100. */
const weights: Record<string, number> = { primary: 100, secondary: 60, official: 50, social: 25, unknown: 10 };
export const weightOf = (r: string | null | undefined) => weights[r ?? 'unknown'] ?? 10;

export type Stance = 'for' | 'against';
/** A risk row counts against the subject (the scorer subtracts it); otherwise supports decides. */
export const stanceOf = (e: { supports: boolean; component?: string | null }): Stance => (e.component === 'risk' || !e.supports ? 'against' : 'for');

export const providerWord = (p: string | null | undefined) => serviceName(p);

const verdict: Record<string, string> = { refuted: 'Claim disproved', weakened: 'Claim weakened', unverifiable: 'Could not check', upheld: 'Held up' };
export const verdictWord = (v: string) => verdict[v] ?? cap(v);

/** The IPCC band a chance falls in, as drawn under the call (the confidence band). */
const bands: [number, number, string][] = [[0, 0.1, 'very unlikely'], [0.1, 0.33, 'unlikely'], [0.33, 0.66, 'as likely as not'], [0.66, 0.9, 'likely'], [0.9, 1, 'very likely']];
export function chanceBand(p: number) { const b = bands.find(([lo, hi]) => p >= lo && p < hi) ?? bands[4]; return { lo: b[0], hi: b[1], word: b[2] }; }
/** The confidence word for a 0 to 1 chance (the desk's words): low under 45%, medium 45 to 69%, high 70% and up. */
export const confidenceWord = (v: number) => (v < 0.45 ? 'low' : v < 0.7 ? 'medium' : 'high');
/** The percent a chance reads as, rounded to the nearest whole percent: "30%". */
export const confidencePct = (v: number) => `${Math.round(Math.max(0, Math.min(1, v)) * 100)}%`;
/** "low (30%)": the confidence word then its percent, for the figure under the label Confidence. */
export function chanceText(p: number | null | undefined): string {
  if (p === null || p === undefined || Number.isNaN(Number(p))) return 'not given yet';
  const v = Number(p);
  return `${confidenceWord(v)} (${confidencePct(v)})`;
}
/** "Confidence low (30%)": the whole phrase, for a sentence or a row line. */
export const confidenceText = (p: number | null | undefined) => `Confidence ${chanceText(p)}`;

/** What a call is measured against, in words: SPY is the S&P 500 (a stock's yardstick), a coin's is BTC. */
const benchmarks: Record<string, string> = { SPY: 'the S&P 500 (SPY)', QQQ: 'the Nasdaq 100 (QQQ)', IWM: 'the Russell 2000 (IWM)' };
export const benchmarkWord = (b: string | null | undefined) => { const k = (b ?? '').trim().toUpperCase() || 'BTC'; return benchmarks[k] ?? k; };
/** The yardstick when the report does not name one: SPY for a stock, BTC otherwise. */
export const defaultBenchmark = (kind: string | null | undefined) => ((kind ?? '').toLowerCase() === 'stock' ? 'SPY' : 'BTC');

/** The relative rating against the benchmark (BTC unless given), the sell side's scale: Outperform, Market perform,
 *  Underperform, "vs SOL". Short form for a figure and a sentence. */
export function callShort(direction: string | null | undefined, benchmark?: string | null): string {
  const b = benchmarkWord(benchmark);
  const d = (direction ?? '').toLowerCase();
  if (d.includes('under')) return `Outperform vs ${b}`;
  if (d.includes('over')) return `Underperform vs ${b}`;
  if (d === 'neutral') return `Market perform vs ${b}`;
  return 'No relative rating yet';
}
export function callSentence(direction: string | null | undefined, days: number | null | undefined, benchmark?: string | null): string {
  const b = benchmarkWord(benchmark);
  const within = days ? `within ${days} days` : 'with no time frame given';
  const d = (direction ?? '').toLowerCase();
  if (d.includes('under')) return `Outperform: expected to do better than ${b} by more than 15% ${within}.`;
  if (d.includes('over')) return `Underperform: expected to do worse than ${b} by more than 15% ${within}.`;
  if (d === 'neutral') return `Market perform: expected to stay within 15% of ${b} either way, ${within}.`;
  return `The research gave no rating against ${b}.`;
}

/** Cause and fix from a raw provider error, code last (plain-language rule 6). Only an admin wallet reads the cause:
 *  everyone else gets one plain sentence, never an AI company, a key, a status code or the error's own words. */
export function errorPlain(raw: string | null | undefined): { line: string; code: string | null } | null {
  if (!raw) return null;
  if (!me.admin) return { line: 'This part of the research did not finish.', code: null };
  const who = /deepseek/i.test(raw) ? 'DeepSeek' : /anthropic|claude/i.test(raw) ? 'Anthropic' : /google|gemini/i.test(raw) ? 'Gemini' : null;
  const m = raw.match(/\b(4\d\d|5\d\d)\b/);
  const code = m ? m[1] : null;
  const credit = /insufficient|balance|credit/i.test(raw);
  const quota = /quota|billing/i.test(raw);
  const phrase = credit || code === '402' ? 'is out of credit. Top it up to continue' : quota ? 'is out of quota. Check its plan and billing' : code === '401' || code === '403' ? 'rejected the key' : code === '404' ? 'does not know the model'
    : code === '408' ? 'timed out' : code === '429' ? 'is getting too many requests' : code === '529' ? 'is overloaded' : code && code >= '500' ? 'had a service error' : null;
  const compile = raw.match(/^(\w+): compile: (.+)$/);
  if (compile) {
    const why = compile[2].split(/;\s*/).map((part) => {
      const [who2, reason = ''] = part.split(/:\s*/);
      const name = providerWord(who2.split('/')[0]);
      const r = /no key/i.test(reason) ? 'has no key' : /cooldown/i.test(reason) ? 'is paused' : reason.trim();
      return `${name} ${r}`;
    });
    return { line: `No AI could run the ${roleWord(compile[1]).toLowerCase()}: ${why.join(', ')}.`, code: null };
  }
  if (/^interrupted by a restart/i.test(raw)) return { line: `${INTERRUPTED}.`, code: null };
  if (/^lost: the worker stopped responding/i.test(raw)) return { line: 'The worker stopped responding in the middle of the session.', code: null };
  const failed = raw.match(/^(\d+) researcher\(s\) failed, (\d+) claims/);
  if (failed) return { line: `${failed[1]} researchers stopped before writing a claim, so there was nothing to review.`, code: null };
  if (who && phrase) return { line: `${who} ${phrase}.`, code: code ? `${who} error ${code}` : null };
  return { line: firstSentence(raw.replace(/\{.*$/, '').trim()) || raw.slice(0, 140), code };
}

export function firstSentence(text: string | null | undefined): string {
  if (!text) return '';
  const t = text.trim();
  const m = t.match(/^(.+?[.!?])(\s|$)/);
  return (m ? m[1] : t).trim();
}

const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const days = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const pad = (n: number) => String(n).padStart(2, '0');
export const clock = (iso: string) => { const d = new Date(iso); return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`; };
export const clockS = (iso: string) => { const d = new Date(iso); return `${clock(iso)}:${pad(d.getUTCSeconds())}`; };
/** "Fri 9 Oct" (a date), with the clock when asked: "Fri 9 Oct 00:41 UTC". Today prints the clock alone. */
export function when(iso: string | null | undefined, withClock = true, now = Date.now()): string {
  if (!iso) return 'not known';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return 'not known';
  const today = new Date(now).toISOString().slice(0, 10) === d.toISOString().slice(0, 10);
  const day = `${days[d.getUTCDay()]} ${d.getUTCDate()} ${months[d.getUTCMonth()]}`;
  if (!withClock) return day;
  return today ? `${clock(iso)} UTC` : `${day} ${clock(iso)} UTC`;
}
export const dayOnly = (iso: string | null | undefined) => (iso ? `${new Date(iso).getUTCDate()} ${months[new Date(iso).getUTCMonth()]}` : 'not known');

/** "45 s", "3 min 10 s", "3 h 57 min". */
export function duration(ms: number | null | undefined): string {
  if (ms === null || ms === undefined || ms < 0 || Number.isNaN(ms)) return 'not known';
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s} s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ${pad(s % 60)} s`;
  return `${Math.floor(m / 60)} h ${pad(m % 60)} min`;
}
export const span = (a: string | null | undefined, b: string | null | undefined) => (a && b ? Date.parse(b) - Date.parse(a) : null);

export const host = (url: string | null | undefined) => (url ? url.replace(/^https?:\/\//, '').replace(/^www\./, '').split(/[/?#]/)[0] : 'no source');
export const shortUrl = (url: string | null | undefined, n = 64) => {
  if (!url) return 'no source';
  const s = url.replace(/^https?:\/\//, '').replace(/^www\./, '');
  return s.length > n ? `${s.slice(0, n - 3)}...` : s;
};
/** A score of 100 as printed: whole numbers bare, halves with one decimal. */
export const scoreText = (n: number | string | null | undefined) => {
  if (n === null || n === undefined || Number.isNaN(Number(n))) return 'not known';
  const v = Number(n);
  return Number.isInteger(v) ? String(v) : v.toFixed(1);
};
export const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
export const cap = (s: string) => (s ? s[0].toUpperCase() + s.slice(1) : s);
/** The first letter lower case, the rest as written ("Market perform vs the S&P 500 (SPY)" keeps its capitals mid sentence). */
export const uncap = (s: string) => (s ? s[0].toLowerCase() + s.slice(1) : s);
export const kindWord = (k: string | null | undefined) => (k ? cap(k) : 'Asset');
