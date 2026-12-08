// The words the research is read in, and the views the pages draw from the engine's answers. A reader sees what was
// found and where it came from, never how the work was done.
import type { Attack, Dive, DiveRow, DiveRun, Evidence, Predicate, ReportAnswer, ReportCall } from './api';
import type { St } from '$lib/kit/icons';
import { dd } from '$lib/desk';

/** A time in the header's words: the hour in local time when it is today, the day otherwise. */
const whenWords = (iso: string) => {
  const t = new Date(iso), now = new Date();
  return t.toDateString() === now.toDateString()
    ? t.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
    : dd(iso).replace(' ', '\u00a0');
};

/** The coin header's dates, one set of words on every layout: "Researched 7 Dec · Updated 09:19, next update 11:00". */
export function bylineWords(researched: string | null | undefined, updated: string | null | undefined, next: string | null | undefined): string {
  const parts: string[] = [];
  if (researched) parts.push(`Researched ${dd(researched).replace(' ', '\u00a0')}`);
  const up = updated && updated !== researched ? `Updated ${whenWords(updated)}` : '';
  const nx = next && Date.parse(next) > Date.now() ? `next update ${whenWords(next)}` : '';
  if (up || nx) parts.push(up && nx ? `${up}, ${nx}` : (up || nx.charAt(0).toUpperCase() + nx.slice(1)));
  return parts.join(' · ');
}

/** The four researchers, in reading order, and what each looks at. */
export const RESEARCHERS: [string, string, string][] = [
  ['project', 'The project', 'What it is, who builds it, what it earns'],
  ['social', 'Social activity', 'Who is talking about it, and whether that is growing'],
  ['narrative', 'The story', 'Why people say it will go up, and whether that holds'],
  ['onchain', 'On-chain data', 'Holders and supply read from Solana; pools and trading from GeckoTerminal']
];
export const FOUR = 'Four researchers look at the project, social activity, the story and on-chain data. A fifth argues against them. Every claim keeps its source.';

const TRUST: Record<string, string> = { primary: '', secondary: 'Reported by others', official: 'From the project', social: 'Social media', unknown: 'Unverified' };
export const trustWord = (r: string | null | undefined) => TRUST[r ?? 'unknown'] ?? 'Unverified';
const WEIGHT: Record<string, number> = { primary: 100, secondary: 60, official: 50, social: 25, unknown: 10 };

export const host = (url: string | null | undefined) => {
  try {
    // a source read through its data service is named by its own site, never by the service's address
    return url ? new URL(url).hostname.replace(/^(www|api|pro-api)\./, '') : '';
  } catch {
    return '';
  }
};
/** Only a web address is ever linked. */
export const safeUrl = (url: string | null | undefined) => (url && /^https?:\/\//i.test(url) && !/^https?:\/\/(pro-)?api\./i.test(url) ? url : null);

const BENCH: Record<string, string> = { BTC: 'Bitcoin', SOL: 'SOL', ETH: 'Ether' };
export const benchWord = (b: string | null | undefined) => BENCH[(b ?? 'BTC').toUpperCase()] ?? (b ?? 'Bitcoin');
/** The longer view in a holder's words. */
export function ratingWord(direction: string | null | undefined): string {
  const d = (direction ?? '').toLowerCase();
  if (d.includes('under')) return 'Undervalued';
  if (d.includes('over')) return 'Overvalued';
  if (d === 'neutral') return 'Fairly valued';
  return '';
}
export const of100 = (v: number | null | undefined) => (v == null ? null : Math.round(v <= 1 ? v * 100 : v));

export type ClaimRow = { key: string; text: string; url: string | null; host: string; trust: string; weight: number; side: 'for' | 'against'; kept: boolean; role: string };
/** Each claim once, with whether it held up: a claim the case against disproved is taken out. */
export function claims(evidence: Evidence[], attacks: Attack[]): ClaimRow[] {
  const out = new Set(attacks.filter((a) => a.verdict === 'refuted').map((a) => a.target_claim_id));
  return evidence.map((e) => ({
    key: e.claim_id ?? String(e.id), text: e.claim, url: safeUrl(e.source_url), host: host(e.source_url) || 'Source not named', trust: trustWord(e.reliability),
    weight: WEIGHT[e.reliability ?? 'unknown'] ?? 10, side: e.component === 'risk' || !e.supports ? 'against' : 'for', kept: !out.has(e.claim_id ?? ''),
    role: e.role ?? (e.claim_id ?? '').replace(/-\d+$/, '')
  }));
}

const OUTCOME: Record<string, string> = { refuted: 'The claim was taken out', weakened: 'The claim was kept, with less weight', unverifiable: 'Could not be checked either way', upheld: 'The claim held up' };
export const outcomeWord = (v: string) => OUTCOME[v] ?? 'Weighed';

export type DiveState = 'done' | 'running' | 'waiting' | 'unfinished' | 'empty';
export const diveState = (status: string, hasReport: boolean): DiveState =>
  status === 'done' ? (hasReport ? 'done' : 'empty') : status === 'failed' || status === 'cancelled' ? 'unfinished' : status === 'running' ? 'running' : 'waiting';
export const DIVE_MARK: Record<DiveState, [St, string]> = { done: ['holds', 'Finished'], running: ['w', 'In progress'], waiting: ['unknown', 'Not started yet'], unfinished: ['unknown', 'Did not finish'], empty: ['unknown', 'Ended without a report'] };
export const rowState = (d: DiveRow): DiveState => diveState(d.status, d.status !== 'done' || !!d.report_id);

/** One researcher's latest go, of the several the dive may hold. */
export function latestRun(runs: DiveRun[], role: string): DiveRun | null {
  const mine = runs.filter((r) => r.role === role).sort((a, b) => Date.parse(a.started_at) - Date.parse(b.started_at));
  return mine.at(-1) ?? null;
}
export const runWord = (r: DiveRun | null, over: boolean): [string, 'check' | 'clock' | 'dash'] =>
  !r ? [over ? 'Did not take part' : 'Not started yet', 'dash'] : r.status === 'done' ? ['Finished', 'check'] : r.status === 'running' ? ['Researching now', 'clock'] : r.status === 'failed' || r.status === 'cancelled' ? ['Did not finish', 'dash'] : ['Not started yet', 'dash'];

/** A researcher's own summary, shown only when it reads as research: one that talks about how the work ran is left out. */
const INSIDE = /\b(sessions?|budgets?|tool (?:calls?|execution)|prompts?|no usable data|unconfigured|not configured|credentials?|API (?:keys?|records|data|distribution)|read API|research modules?|confidence cap(?:s|ped)?|capping confidence|timeouts?|data gaps|after \d+ turns|contrarian|synthesis)\b/i;
export const readerText = (t: string | null | undefined) => (t && !INSIDE.test(t) ? t : '');

/** Lines the research wrote, as a reader gets them: its own reference marks taken off, and any line about how the work ran left out. */
const WHY = '(?:fail(?:ed|s|ure)?|errors?|RPC|APIs?|limits?|rate.?limit(?:ed|s)?|time(?:d)? ?outs?|restrict(?:ed|ions?)|unavailable|get[A-Z]\\w+)';
/** A line without the tail that says why a read failed: the bracket at its end, or the "due to" after it. */
export const noWhy = (t: string) => {
  const cut = t.replace(new RegExp(`\\s*\\([^()]*\\b${WHY}\\b[^()]*\\)\\s*(\\.?)\\s*$`), '$1').replace(new RegExp(`,?\\s+due to\\b[^.]*\\b${WHY}\\b[^.]*(\\.?)\\s*$`), '$1');
  return cut.trim().length > 12 ? cut.trim() : t;
};
export const readerLines = (lines: (string | null | undefined)[] | null | undefined) =>
  (lines ?? []).map((t) => readerText(noWhy((t ?? '').replace(/\s*\((?:[a-z_]+-\d+)(?:,\s*[a-z_]+-\d+)*\)/gi, '').trim()))).filter(Boolean);

const trim0 = (n: number, d = 1) => String(Number(n.toFixed(d)));
const dollars = (v: number) => (v >= 1e9 ? `$${trim0(v / 1e9, 2)} billion` : v >= 1e6 ? `$${trim0(v / 1e6)} million` : `$${v.toLocaleString('en-US')}`);
/** Research text as a reader gets it: numbers with their signs and units, "the view" for the research's own word for it. */
/** The engine's own names for the figures it reads ("Value.market_cap"), as the reader says them. */
const FIELDS: Record<string, string> = {
  market_cap: 'the market value', fdv: 'the fully diluted value', price: 'the price', price_usd: 'the price', volume_24h: 'trading over 24 hours',
  volume_vs_20d: 'trading volume against its 20-day average', volume_vs_30d: 'trading volume against its 30-day average', liquidity_usd: 'the money in its pools',
  pool_liquidity: 'the money in its pools', tvl: 'the money locked in it', holders: 'the number of holders', top10_pct: 'the share the 10 largest holders hold', rsi_14: 'the 14-day RSI'
};
const FIELD = /\b(?:Value|Flow|Chain|Supply|Market|Price|Holders|Pools|Liquidity|Social|Momentum)\.([a-z][a-z0-9_]*)\b/g;
const cap1 = (x: string) => x.charAt(0).toUpperCase() + x.slice(1);
/** Field paths become the reader's words, or their sentence goes; loose figures are rounded as the page rounds them. */
const plainFigures = (t: string) =>
  t
    .split(/(?<=[.!?])\s+/)
    .map((x) => x.replace(FIELD, (m, k: string, at: number) => (FIELDS[k] ? (at === 0 ? cap1(FIELDS[k]) : FIELDS[k]) : m)))
    .filter((x) => !FIELD.test(x) || ((FIELD.lastIndex = 0), false))
    .join(' ')
    .replace(/\$?(\d[\d,]*(?:\.\d+)?)\s+dollars\b/gi, (_, n: string) => dollars(Number(n.replace(/,/g, ''))))
    .replace(/(\d+(?:\.\d+)?)\s*(?:x\s+)?multiple\b/gi, (_, n: string) => `${trim0(Number(n), 2)} times`)
    .replace(/(?<![\d.,$])(\d+\.\d{3,})(?![\d])/g, (_, n: string) => trim0(Number(n), 2));
export const tidy = (t: string | null | undefined) =>
  plainFigures(t ?? '')
    .replace(/(-?)\$?(\d[\d,]*(?:\.\d+)?)\s*USD\b/g, (_, neg: string, n: string) => (neg ? '−' : '') + dollars(Number(n.replace(/,/g, ''))))
    // engine shorthand: "78M USD" is $78M, "11.88x" is 11.88 times, "24h" is 24-hour
    .replace(/(?<![\w.$])(\d+(?:\.\d+)?)\s*([KMB])\s+USD\b/g, (_, n: string, u: string) => '$' + n + u)
    .replace(/(?<![\w.])(\d+(?:\.\d+)?)x\b/g, (_, n: string) => trim0(Number(n), 2) + ' times')
    .replace(/(?<![\w.])(\d+)h\b/g, (_, n: string) => n + '-hour')
    .replace(/(-?)(\d+(?:\.\d+)?)\s*percent\b/gi, (_, neg: string, n: string) => `${neg ? '−' : ''}${trim0(Number(n), 2)}%`)
    .replace(/(?<![\d.])(\d+)\.(\d+)%/g, (_, i: string, f: string) => { const v = Number(`${i}.${f}`); return `${v >= 10 ? Math.round(v) : trim0(v, 1)}%`; })
    .replace(/\bThe thesis\b/g, 'The view').replace(/\bthesis\b/gi, 'view')
    .replace(/\b(20\d\d)-(\d\d)-(\d\d)\b/g, (_, y: string, m: string, d: string) => isoDay(y, m, d))
    .replace(/\$(\d+(?:\.\d+)?)\s?([KMB])\b/g, (_, n: string, u: string) => '$' + inWords(Number(n) * UNIT[u]))
    .replace(/(?<![\d.,])(\d{1,3}(?:,\d{3}){2,})(?![\d,])/g, (_, n: string) => inWords(Number(n.replace(/,/g, ''))))
    .replace(/\b(\w+) \(\1\)/g, '$1')
    .replace(/\b(\w[\w ]*?) protocol has an? (\w+) of (\$[\d.]+(?: (?:thousand|million|billion))?)/g, '$1 holds $3 in $2')
    .replace(/\$(\d+)\.(\d*?)0+ (thousand|million|billion)\b/g, (_, i: string, f: string, u: string) => `$${i}${f ? '.' + f : ''} ${u}`)
    // a dollar figure under a million reads to two figures, as the page says money elsewhere: "about $680,000"
    .replace(/(\babout )?\$(\d{1,3},\d{3})(?![\d,]|\.\d)/g, (_, ab: string | undefined, n: string, at: number, all: string) => `${/^\s*$|[.!?]\s+$/.test(all.slice(0, at)) ? 'About' : 'about'} $${twoFigures(Number(n.replace(/,/g, '')))}`)
    .replace(/^[^"“”]*$/, (x) => x.replace(/\btokens\b/g, 'coins').replace(/\btoken\b/g, 'coin'));
/** 676,584 to two significant figures, with commas: "680,000". */
const twoFigures = (v: number) => { const p = 10 ** Math.max(0, Math.floor(Math.log10(v)) - 1); return (Math.round(v / p) * p).toLocaleString('en-US'); };
const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
/** "2026-12-07" as the page says a day: "7 Dec", with the year when it is not this year. */
const isoDay = (y: string, m: string, d: string) => `${Number(d)} ${MON[Number(m) - 1] ?? m}${Number(y) === new Date().getUTCFullYear() ? '' : ' ' + y}`;
const UNIT: Record<string, number> = { K: 1e3, M: 1e6, B: 1e9 };
/** A large number in words, two figures where it needs them: 2,672,053 is "2.7 million", 705,272,243 "705 million". */
const inWords = (v: number) => {
  const [d, w] = v >= 1e9 ? [1e9, 'billion'] : v >= 1e6 ? [1e6, 'million'] : v >= 1e3 ? [1e3, 'thousand'] : [1, ''];
  const x = v / d, r = x >= 10 ? Math.round(x) : Math.round(x * 10) / 10;
  return w ? `${r} ${w}` : String(r);
};
/** Mandate never says buy, sell or avoid: a sentence that names a stance is left out. */
const STANCE = /\b(stance|(?:should|must|time to) (?:buy|sell|avoid|exit|accumulate)|we recommend|recommendation)\b/i;
export const noStance = (t: string | null | undefined) =>
  tidy(t).split(/(?<=[.!?])\s+/).filter((x) => x && !STANCE.test(x)).join(' ');

/** A deep dive as it is read: each researcher's claims, the case against with what became of each claim, the sources. */
export function diveView(d: Dive, rep: ReportAnswer | null) {
  const every = claims(rep?.evidence ?? [], d.attacks);
  // the four researchers' claims are the ones counted; what the fifth brought is read in the case against
  const all = every.filter((c) => RESEARCHERS.some(([k]) => k === c.role));
  const byKey = new Map(every.map((c) => [c.key, c]));
  const over = d.bundle.status === 'done' || d.bundle.status === 'failed' || d.bundle.status === 'cancelled';
  const roles = RESEARCHERS.map(([key, name, what]) => {
    const run = latestRun(d.runs, key);
    const mine = all.filter((c) => c.role === key);
    return { key, name, what, run, word: runWord(run, over), summary: readerText(run?.summary), claims: mine, kept: mine.filter((c) => c.kept).length, count: mine.length || (run?.status === 'done' ? run.evidence_rows : 0) };
  });
  const against = d.attacks.map((a) => ({ text: a.attack, about: byKey.get(a.target_claim_id)?.text ?? '', outcome: outcomeWord(a.verdict), settle: a.resolving_fact ?? '' }));
  const hosts = new Map<string, number>();
  for (const c of all) hosts.set(c.host, (hosts.get(c.host) ?? 0) + 1);
  const sources = [...hosts.entries()].sort((a, b) => b[1] - a[1]);
  return { roles, against, sources, total: all.length, kept: all.filter((c) => c.kept).length, state: diveState(d.bundle.status, !!d.report) };
}

/** Bull, base and bear, in that order, with chances as whole percents. */
export function cases(call: ReportCall | null | undefined) {
  const order = ['bull', 'base', 'bear'];
  return (call?.scenarios ?? [])
    .filter((s) => order.includes(s.name))
    .sort((a, b) => order.indexOf(a.name) - order.indexOf(b.name))
    .map((s) => ({ name: s.name.charAt(0).toUpperCase() + s.name.slice(1), chance: s.probability == null ? null : Math.round(s.probability * 100), move: s.implied_change_pct, why: s.assumption }));
}
export const signed = (v: number | null | undefined, digits = 0) => (v == null ? '' : `${v > 0 ? '+' : v < 0 ? '−' : ''}${Math.abs(v).toFixed(digits)}%`);

const PART: Record<string, string> = {
  project_quality: 'The project', traction: 'Real use', team: 'The team', development: 'Building', tokenomics: 'Supply', liquidity: 'Pools and trading',
  onchain: 'On-chain data', social: 'Social activity', attention: 'Attention', narrative: 'The story', mispricing: 'Price against value', risk: 'Risks'
};
export const partWord = (k: string) => PART[k] ?? k.replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase());

/** A longer-view condition's state in the page's four marks. */
export function predState(p: Predicate): [St, string] {
  if (p.state === 'breached' || p.state === 'broken') return ['broken', 'Broken'];
  if (p.state === 'tripping') return ['out', `Outside its limit, ${p.trip_count} of ${p.required} checks in a row`];
  if (p.state === 'unevaluable') return ['unknown', 'Could not check'];
  return ['holds', 'Within limit'];
}
const WEIGHTS: Record<string, string> = { fatal: 'The view depends on this', structural: 'Weakens the view', watch: 'Worth watching' };
export const predWeight = (p: Predicate) => WEIGHTS[p.severity] ?? '';

/** "below fair value", from the gap between price and worth. */
export function valueWord(gap: number | null | undefined, word?: string | null): string {
  if (gap == null) return word ? word.charAt(0).toUpperCase() + word.slice(1) : '';
  if (Math.abs(gap) < 5) return 'Close to fair value';
  return gap < 0 ? 'Below fair value' : 'Above fair value';
}
export const big = (v: number | null | undefined) =>
  v == null ? '' : v >= 1e9 ? `$${(v / 1e9).toFixed(2)}B` : v >= 1e6 ? `$${(v / 1e6).toFixed(1)}M` : v >= 1e3 ? `$${(v / 1e3).toFixed(1)}K` : `$${v.toFixed(0)}`;

/** An answer cut into its words and the sources it cites: "[S5, W6]" or "(S5)" become the sources with those refs, in
 * order and once each; a ref none of the sources carries is left out, and so is the bracket. A stop just after the
 * refs comes before the chips. */
export type Cited<T> = { text: string } | { src: T };
export function citeRefs<T extends { ref?: string }>(text: string, sources: T[] | null | undefined): Cited<T>[] {
  const by = new Map((sources ?? []).filter((x) => x.ref).map((x) => [x.ref!.toUpperCase(), x]));
  const out: Cited<T>[] = [];
  const re = /\s*[[(]\s*([SW]\d+(?:\s*[,;]\s*[SW]\d+)*)\s*[\])]/gi;
  let at = 0;
  for (const m of text.matchAll(re)) {
    if (m.index! > at) out.push({ text: text.slice(at, m.index) });
    at = m.index! + m[0].length;
    // a full stop or comma right after the refs goes before the chips, so it never starts a line of its own
    const stop = /^[.,;:!?]/.exec(text.slice(at));
    if (stop) (out.push({ text: stop[0] }), (at += 1));
    const seen = new Set<string>();
    for (const r of m[1].split(/[,;]/).map((x) => x.trim().toUpperCase())) {
      const hit = by.get(r);
      if (hit && !seen.has(r)) (seen.add(r), out.push({ src: hit }));
    }
  }
  if (at < text.length) out.push({ text: text.slice(at) });
  return out;
}

/** "What Mandate could not check" as plain lines: the coin's missing facts and the read's gaps merged, each said once,
 *  with the coin's symbol. Field names, ids, "=None" and "snapshot(s)" never reach the page; a line still holding one
 *  is left out. */
export function plainGaps(missing: { label?: string; reason: string }[], gaps: { line: string }[], sym: string): string[] {
  const out: string[] = [];
  const add = (l: string) => { if (l && !out.includes(l)) out.push(l); };
  const S = sym || 'this coin';
  const RAW = /\b[a-z]+_[a-z0-9_]+\b|=\s*None|\bNone\b|\bnull\b|snapshot\(s\)|\b[A-Z][a-z]+\.[a-z_]+\b/;
  const plainLabel = (l?: string) => (l && !RAW.test(l) && !/^(Dev|Social)\b/.test(l) ? l : '');
  const say = (t: string, label?: string): string => {
    t = t.trim();
    if (/GitHub repository|developer_data|code repository|issue counts|total_issues|pull_requests|commit_count/i.test(t))
      return `CoinGecko lists no code repository for ${S}, so there is no code activity to show.`;
    // a source line that does not name its source says nothing the reader can use
    if (/^Mandate could not read the source\b/.test(t)) return '';
    if (/not a chain DefiLlama tracks/i.test(t)) return `DefiLlama does not list ${S}, so there is no number for money held in it.`;
    let m = t.match(/^Only (\d+) day\(s\) of Mandate's own (\w+) read\w*; a condition needs (\d+)\.?$/);
    if (m) {
      const n = Number(m[1]), where = m[2].charAt(0).toUpperCase() + m[2].slice(1);
      return `Mandate has ${S}'s ${where} numbers from ${n} ${n === 1 ? 'day' : 'days'} so far; a condition on it needs ${m[3]} days.`;
    }
    if (/^No reading yet:/.test(t)) {
      const where = label?.match(/\b(Telegram|Discord|X)\b/)?.[1];
      return where ? `Mandate has no ${where} numbers for ${S} yet.` : `Mandate has no social numbers for ${S} yet.`;
    }
    t = t.replace(/\bfor [a-z0-9]+(?:-[a-z0-9]+)+\b/g, `for ${S}`).replace(/(\d+) day\(s\)/g, (_, n) => `${n} ${n === '1' ? 'day' : 'days'}`);
    if (RAW.test(t) || /\b[a-z0-9]+(?:-[a-z0-9]+){2,}\b/.test(t)) return '';
    // a reason that does not name its fact keeps the fact's own label in front of it
    const l = plainLabel(label);
    if (l && /^Mandate (did|could) not read this coin/.test(t)) return `${l.replace(/\.$/, '')}. ${t}`;
    // the coin by its symbol: "Mandate has read JTO's Discord", "money kept in JTO's app"
    return t.replace(/^Mandate has read (Telegram|Discord|X) /, `Mandate has read ${S}'s $1 `).replace(/\bthis coin's\b/g, `${S}'s`).replace(/\bfor this coin\b/g, `for ${S}`);
  };
  for (const x of missing) add(say(x.reason, x.label));
  // a gap with no label repeats a missing fact's reason: the labelled line already says it
  for (const g of gaps) { const l = say(g.line); if (!l.startsWith('Mandate has no social numbers') && !out.some((o) => o.endsWith(' ' + l))) add(l); }
  // a channel with no numbers yet goes when another line shows it has some
  return out.filter((o) => {
    const n = o.match(/^Mandate has no (\w+) numbers for /);
    if (n) return !out.some((x) => x.includes(`'s ${n[1]} numbers from`) || x.includes(`'s ${n[1]} on `));
    // one code line: "no code repository" already says there is no code activity
    return !(/^CoinGecko has no code activity\b/.test(o) && out.some((x) => x.startsWith('CoinGecko lists no code repository')));
  });
}
