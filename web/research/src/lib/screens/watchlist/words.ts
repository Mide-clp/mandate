/**
 * Watchlists words and numbers (component-plain-language): every sentence and figure the screen shows is built here
 * from the API's fields, so the components only place them. Negatives use the hyphen-minus (typography rule), dates
 * outside today carry the weekday, no dashes anywhere.
 */
import type { WatchItem, ItemPrice, AlertRule, ItemResearch, ResearchPreview, BatchPreview, ResearchBudget } from './api';

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

/** A coin price: two decimals at or above $1, four significant figures below (a memecoin at $0.00002574 keeps its digits). */
export function price(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  if (v === 0) return '$0.00';
  if (Math.abs(v) >= 1) return `$${v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
  const s = v.toPrecision(4);
  const n = Number(s);
  // toPrecision may answer in exponent form below 1e-6; spell the decimals out instead.
  const digits = Math.max(0, -Math.floor(Math.log10(Math.abs(n))) + 3);
  return `$${n.toFixed(Math.min(12, digits)).replace(/(\.\d*?[1-9])0+$/, '$1').replace(/\.0+$/, '')}`;
}

/** A move in percent with its sign: +67.1%, -46.5%, 0.0%. */
export function pct(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  const a = Math.abs(v);
  const body = a >= 1000 ? Math.round(a).toLocaleString('en-US') : a.toFixed(1);
  return `${v > 0.05 ? '+' : v < -0.05 ? '-' : ''}${body}%`;
}
/** Unsigned, for sentences that already say up or down. */
export const pctWord = (v: number) => `${Math.abs(v) >= 1000 ? Math.round(Math.abs(v)).toLocaleString('en-US') : Math.abs(v).toFixed(1)}%`;

/** Money in a pool: $4.5M, $612K, $940. */
export function usdShort(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return 'not known';
  const a = Math.abs(v);
  const sign = v < 0 ? '-' : '';
  if (a >= 1e9) return `${sign}$${(a / 1e9).toFixed(1)}B`;
  if (a >= 1e6) return `${sign}$${(a / 1e6).toFixed(1)}M`;
  if (a >= 1e3) return `${sign}$${Math.round(a / 1e3)}K`;
  return `${sign}$${Math.round(a)}`;
}

/** Sun 14 Sep (UTC), with the year when it is not this year. */
export function day(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return 'not known';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return 'not known';
  const y = d.getUTCFullYear() === new Date(now).getUTCFullYear() ? '' : ` ${d.getUTCFullYear()}`;
  return `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}${y}`;
}
export const hhmm = (iso: string | number) => { const d = new Date(iso); return `${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')} UTC`; };

const CHAIN: Record<string, string> = { solana: 'Solana', evm: 'EVM chain', ethereum: 'Ethereum', base: 'Base', bsc: 'BNB Chain' };
/** The card kicker: Token · Solana, Coin · Native coin, Coin · Ethereum, Protocol · Chain not known, Stock · Nasdaq. The
 *  chain is the core's place (it never guesses); a row without one keeps the stored chain. */
export function kindLine(it: Pick<WatchItem, 'asset_type' | 'chain' | 'kind' | 'place'> & { exchange?: string }): string {
  if (it.asset_type === 'stock' || it.kind === 'stock') return it.exchange ? `Stock · ${it.exchange}` : 'Stock';
  if (it.asset_type === 'fx') return 'Currency';
  const kind = it.kind === 'protocol' ? 'Protocol' : it.kind === 'project' ? 'Project' : it.asset_type === 'coin' || it.kind === 'coin' ? 'Coin' : 'Token';
  if (it.place) return `${kind} · ${it.place.label}`;
  if (kind !== 'Token') return kind;
  const c = CHAIN[it.chain] ?? (it.chain ? it.chain[0].toUpperCase() + it.chain.slice(1) : '');
  return c ? `Token · ${c}` : 'Token';
}

/** The big line when there is no move to show: still checking, no price (the reason is under it), or no entry price. */
export function noMoveWord(it: Pick<WatchItem, 'entry_price'>, q: ItemPrice | undefined): string {
  if (!q) return 'Checking price';
  if (q.price === null) return 'Price unavailable';
  if (it.entry_price === null) return 'No entry price';
  return 'No move yet';
}
export const shortId = (s: string) => (s.length > 14 ? `${s.slice(0, 4)}...${s.slice(-4)}` : s);
/** What the user calls it: the symbol, else the name, else a shortened address. */
export const nameOf = (it: Pick<WatchItem, 'symbol' | 'name' | 'identifier'>) => it.symbol || it.name || shortId(it.identifier);

/** The move since added, from the core's change_pct (it divides by the entry price); null when either is missing. */
export const moveOf = (q: ItemPrice | undefined): number | null => (q && typeof q.change_pct === 'number' && Number.isFinite(q.change_pct) ? q.change_pct : null);

export function moveSentence(it: WatchItem, q: ItemPrice | undefined, now = Date.now()): string {
  const m = moveOf(q);
  const when = day(it.added_at, now);
  if (it.entry_price === null) return `No price was recorded when you added it on ${when}, so there is no move to show.`;
  if (!q) return `Checking the price now. You added it at ${price(it.entry_price)} on ${when}.`;
  if (q.price === null) return `Price unavailable${q.why ? `: ${q.why.replace(/\.$/, '')}` : ''}. You added it at ${price(it.entry_price)} on ${when}.`;
  if (m === null || Math.abs(m) < 0.05) return `Flat since you added it on ${when}.`;
  return `${m > 0 ? 'Up' : 'Down'} ${pctWord(m)} since you added it on ${when}.`;
}

const SOURCE: Record<string, string> = { dexscreener: 'DexScreener', coingecko: 'CoinGecko', coingecko_onchain: 'CoinGecko on chain', coinmarketcap: 'CoinMarketCap', coinmarketcap_dex: 'CoinMarketCap DEX', yahoo: 'Yahoo Finance', frankfurter: 'Frankfurter', fmp: 'FMP', stored: 'the last stored price' };
export const sourceWord = (s: string | undefined) => (s ? (SOURCE[s] ?? s[0].toUpperCase() + s.slice(1)) : 'not known');

export type Ranked = { it: WatchItem; move: number };
export const ranked = (items: WatchItem[], prices: Record<string, ItemPrice> | undefined): Ranked[] =>
  items.flatMap((it) => { const m = moveOf(prices?.[it.id]); return m === null || it.pending ? [] : [{ it, move: m }]; }).sort((a, b) => b.move - a.move);

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
const median = (xs: number[]) => { const s = [...xs].sort((a, b) => a - b); const m = s.length >> 1; return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2; };

/** The lede for the open list: a figure (how many are up), the head and a detail naming the leader and the laggard. */
export function lede(listName: string, items: WatchItem[], prices: Record<string, ItemPrice> | undefined, state: { pending: boolean; error: boolean; checkedAt: number | null }) {
  const real = items.filter((i) => !i.pending);
  const kicker = `${listName} · ${plural(real.length, 'coin')}`;
  if (!real.length) return { kicker, figure: null, head: 'Nothing on this list yet.', detail: 'Add a token by its address, or a coin or stock by its ticker, and its price is noted at that moment.' };
  if (state.error && !prices) return { kicker, figure: null, head: 'Live prices are not answering right now.', detail: 'The coins are listed below with the price each had when you added it.' };
  if (state.pending && !prices) return { kicker, figure: null, head: `Checking prices for ${plural(real.length, 'coin')}.`, detail: '' };
  const r = ranked(real, prices);
  const unpriced = real.length - r.length;
  if (!r.length) return { kicker, figure: null, head: 'None of these coins has a live price right now.', detail: unpriced ? 'They show the price each had when you added it.' : '' };
  const up = r.filter((x) => x.move > 0.05).length;
  const best = r[0], worst = r[r.length - 1];
  const parts: string[] = [];
  if (best.move > 0.05) parts.push(`${nameOf(best.it)} leads at ${pct(best.move)}`);
  if (worst.move < -0.05 && worst !== best) parts.push(`${nameOf(worst.it)} is down ${pctWord(worst.move)}`);
  if (!parts.length) parts.push(`${nameOf(best.it)} has moved most, ${pct(best.move)}`);
  let detail = `${parts.join('; ')}.`;
  if (unpriced) detail += ` ${plural(unpriced, 'coin has', 'coins have')} no live price.`;
  return { kicker, figure: `${up} of ${r.length}`, head: up === 1 ? 'is up since you added it.' : 'are up since you added them.', detail };
}

/** The caption under the spread, in its own voice. */
export function spreadCaption(r: Ranked[]): string {
  if (!r.length) return 'Each coin lands here once it has a live price.';
  if (r.length === 1) return `${nameOf(r[0].it)} is the only coin with a live price, at ${pct(r[0].move)}.`;
  const best = r[0], worst = r[r.length - 1];
  return `From ${pct(worst.move)} (${nameOf(worst.it)}) to ${pct(best.move)} (${nameOf(best.it)}); the middle of the list sits at ${pct(median(r.map((x) => x.move)))}.`;
}

/** The global price alert rule in one sentence, or null when there is none. */
export function alertRuleSentence(rules: AlertRule[] | undefined): string | null {
  const r = rules?.find((x) => x.type === 'price_vs_entry' && x.enabled && x.scope === 'global');
  if (!r) return null;
  const down = Number(r.params.down_pct), up = Number(r.params.up_pct);
  const parts = [Number.isFinite(down) && down > 0 ? `falls ${down}%` : '', Number.isFinite(up) && up > 0 ? `rises ${up}%` : ''].filter(Boolean);
  return parts.length ? `You get a note when a coin ${parts.join(' or ')} from where you added it.` : null;
}

/** The add bar's guess: a Solana mint or an EVM contract is a token; anything else is a ticker. */
export const looksLikeAddress = (s: string) => /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(s.trim()) || /^0x[0-9a-fA-F]{40}$/.test(s.trim());
/** The core's error, without its machine prefix ("not found: "). */
export const apiWords = (msg: string) => { const s = msg.replace(/^(not found|forbidden by the watchlist owner rules):\s*/i, '').trim(); return s ? s[0].toUpperCase() + s.slice(1) : 'Mandate refused it'; };

/** An open price alert in plain words, from its payload: "CHIBI fell 98.4% from where you added it." Falls back to
 *  the core's sentence when the payload lacks the move. */
export function alertWords(a: { body: string; payload: { pct?: number; reference_kind?: string } | null }, name: string | null): string {
  const p = a.payload?.pct;
  if (typeof p !== 'number' || !Number.isFinite(p) || !name) return a.body;
  const from = a.payload?.reference_kind === 'entry' || !a.payload?.reference_kind ? 'from where you added it' : 'from where it was';
  return `${name} ${p < 0 ? 'fell' : 'rose'} ${pctWord(p)} ${from}.`;
}

/** A passed or screened out coin's stamp: "Passed Sat 11 Oct", or who screened it out when it was not the user. */
export function rejectedLine(it: Pick<WatchItem, 'rejected_at' | 'rejected_by'>, now = Date.now()): string | null {
  if (!it.rejected_at) return null;
  const by = it.rejected_by && it.rejected_by !== 'you' ? `Screened out by the ${it.rejected_by === 'settings' ? 'settings rules' : 'desk'}` : 'Passed';
  return `${by} ${day(it.rejected_at, now)}`;
}
export const isRejected = (it: Pick<WatchItem, 'rejected_at'>) => !!it.rejected_at;

/** Research takes coins, tokens, protocols, projects and stocks (a stock runs the equity researchers on its SEC filings);
 *  currencies and cash have nothing to research. A Mandate pick is offered again once its research is RECENT_DAYS old (the
 *  mandate keeps its own picks researched); anything you added can be researched again at any time. */
const RESEARCHABLE = new Set(['token', 'memecoin', 'coin', 'project', 'protocol', 'stock']);
export const RECENT_DAYS = 14;
type Researchy = Pick<WatchItem, 'kind' | 'added_by' | 'pending'> & { research?: ItemResearch | null };
const reportAge = (it: Researchy, now: number) => (it.research?.report_at ? (now - Date.parse(it.research.report_at)) / 86_400_000 : null);
export const isMandatePick = (it: Pick<WatchItem, 'added_by'>) => it.added_by === 'mandate';
export function canResearch(it: Researchy, now = Date.now()): boolean {
  if (it.pending || !RESEARCHABLE.has(it.kind)) return false;
  const age = reportAge(it, now);
  return !(isMandatePick(it) && age !== null && age < RECENT_DAYS);
}
/** Why Research this is unavailable for an item, in a line for the menu or a toast. */
export function researchWhy(it: Researchy, now = Date.now()): string {
  if (!RESEARCHABLE.has(it.kind)) return 'Currencies and cash have nothing to research.';
  const age = reportAge(it, now);
  if (isMandatePick(it) && age !== null && age < RECENT_DAYS) {
    const left = Math.max(1, Math.ceil(RECENT_DAYS - age));
    return `We researched it ${ago(it.research?.report_at, now)}; Research again opens in ${left} day${left === 1 ? '' : 's'}.`;
  }
  return '';
}
/** The action's words: Research this stock, Research this, or Research again once there is a report. */
export function researchLabel(it: Pick<WatchItem, 'kind'> & { research?: ItemResearch | null }): string {
  if (it.research?.report_id) return 'Research again';
  return it.kind === 'stock' ? 'Research this stock' : 'Research this';
}

/** The card's research chip: the stage while a deep dive runs, then nothing (the score line takes over). */
const STAGE: Record<string, string> = {
  queued: 'Deep dive queued', waiting: 'Waiting for an AI service', researching: 'Researching', testing: 'Testing the case',
  writing: 'Writing the report', failed: 'Deep dive did not finish',
};
export const stageWord = (r: ItemResearch | null | undefined) => (r && STAGE[r.stage]) || null;
export const stageLive = (r: ItemResearch | null | undefined) => !!r && ['queued', 'waiting', 'researching', 'testing', 'writing'].includes(r.stage);
/** The step a deep dive is on, out of four, for the card's progress line. */
export const stageStep = (r: ItemResearch | null | undefined) => (!r ? 0 : ({ queued: 1, waiting: 1, researching: 2, testing: 3, writing: 4 } as Record<string, number>)[r.stage] ?? 0);

/** "Undervalued" from the report's value word. */
export const valueWord = (w: string | undefined | null) => (w ? w[0].toUpperCase() + w.slice(1) : null);
/** The evidence score line: "Evidence 72 of 100 · Undervalued". */
export function reportLine(r: ItemResearch | null | undefined): string | null {
  if (!r || r.stage !== 'done' && !r.report_id) return null;
  if (!r.report_id) return null;
  const score = r.score === null || r.score === undefined ? 'Evidence strength not given yet' : `Evidence strength ${Math.round(r.score)} of 100`;
  const v = valueWord(r.value_word);
  return v ? `${score} · ${v}` : score;
}

/** How long ago, in days: "today", "yesterday", "2 days ago", "3 weeks ago". */
export function ago(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return 'never';
  const days = Math.floor((now - Date.parse(iso)) / 86_400_000);
  if (!Number.isFinite(days)) return 'not known';
  if (days <= 0) return 'today';
  if (days === 1) return 'yesterday';
  if (days < 14) return `${days} days ago`;
  if (days < 60) return `${Math.round(days / 7)} weeks ago`;
  return `${Math.round(days / 30)} months ago`;
}

/** Money for a deep dive in words: "about 11 cents", "about $1.20", "under a cent". Null when it cannot be sized. */
export function costWords(usd: string | null | undefined): string | null {
  if (usd === null || usd === undefined || usd === '') return null;
  const v = Number(usd);
  if (!Number.isFinite(v)) return null;
  if (v < 0.005) return 'under a cent';
  if (v < 1) { const c = Math.round(v * 100); return `about ${c} cent${c === 1 ? '' : 's'}`; }
  return `about $${v.toFixed(2)}`;
}
const capWords = (usd: string | null | undefined) => { const w = costWords(usd); return w ? w.replace(/^about /, '') : null; };

/** The research confirm, every sentence from the core's preview: the title, the body (cost, cap, AI state, when last
 *  researched) and the confirm label. `blocked` is set when nothing can be queued (one is already open, or the coin
 *  cannot be researched). */
export function researchCopy(p: ResearchPreview, now = Date.now()) {
  const name = p.name || 'this asset';
  if (!p.researchable) {
    const why = p.why || 'Currencies and cash have nothing to research.';
    return { title: `Research ${name}?`, body: `${why} Nothing is queued.`, confirm: 'Research', blocked: why };
  }
  if (p.open) {
    const what = p.open.status === 'running' ? 'is running now' : `has waited in the queue since ${hhmm(p.open.created_at)}`;
    return { title: `${name} is already being researched`, body: `A deep dive for ${name} ${what}. A second one would only pay twice for the same answer, so none is queued.`, confirm: 'Research', blocked: 'A deep dive is already queued or running.' };
  }
  const c = p.cost;
  const cost = costWords(c.usd);
  const model = c.model ? ` with ${c.model}` : '';
  const stock = p.kind === 'stock';
  const cap = capWords(c.cap_usd);
  const parts: string[] = [];
  if (stock) {
    // three sentences at most: what it reads, what it costs with the cap, and where it waits
    parts.push(`It reads ${name}'s SEC filings, fundamentals and insider trades and writes a research note with its thesis and its invalidation.`);
    parts.push(cost ? `One deep dive costs ${cost}${model} at last week's sizes${cap ? `, never more than ${cap}` : ''}.` : `There is no recent deep dive to size the cost on${model ? `; it runs${model}` : ''}.`);
  } else {
    parts.push(cost ? `One deep dive costs ${cost}${model} at last week's sizes${c.partial ? ', part of it unsized' : ''}.` : `There is no recent deep dive to size the cost on${model ? `; it runs${model}` : ''}.`);
    if (cap) parts.push(`Your per deep dive cap is ${cap}, so it stops there whatever happens.`);
  }
  const wait = budgetWait(p.budget);
  if (c.kill_switch) parts.push('The kill switch is on: it will wait in the queue until you resume.');
  else if (wait) parts.push(wait);
  else if (c.all_off) parts.push('No AI service is on: it will wait in the queue until you turn one on, and nothing is spent until then.');
  else if (c.waiting) parts.push('Nothing can run it right now, so it waits in the queue and retries.');
  const title = p.last_researched ? `Researched ${ago(p.last_researched, now)}: research ${name} again?` : `Research ${name}?`;
  return { title, body: parts.join(' '), confirm: p.last_researched ? 'Research again' : stock ? 'Research this stock' : 'Research this',
    blocked: null as string | null, waits: !!wait };
}

/** The Deep research budget or pause in one sentence, when a deep dive queued now would wait for it; null when it can
 *  start (the core's own words: "Today's Deep research budget is spent ($1.70 of $1.70), so it is queued now and starts
 *  after the reset at 00:00 UTC (1:00 pm NZ)."). */
export function budgetWait(b: ResearchBudget | undefined | null): string | null {
  if (!b) return null;
  if (b.halted || b.paused || b.spent) return b.sentence || null;
  return null;
}

/** The batch confirm: one deep dive per ticked item that can be researched, what they cost together, the budget they
 *  meet, and a row per item ("about 13 cents", "already queued", why not). */
export function batchCopy(b: BatchPreview) {
  const n = b.count;
  const what = (x: number) => `${x} deep dive${x === 1 ? '' : 's'}`;
  const total = costWords(b.total_usd);
  const parts: string[] = [];
  if (!n) parts.push('None of the ticked items can be queued, so nothing is sent.');
  else parts.push(total ? `${what(n)} cost ${total} together at last week's sizes.` : `${what(n)} are queued in your queue.`);
  const wait = budgetWait(b.budget);
  if (wait) parts.push(wait);
  else if (n && b.budget && b.budget.fits >= 0 && b.budget.fits < n) {
    parts.push(`Today's Deep research budget starts about ${b.budget.fits} of them; the rest wait in the queue until the reset${b.budget.until ? ` at ${b.budget.until}` : ''}.`);
  }
  if (b.skipped) parts.push(`${b.skipped} ticked item${b.skipped === 1 ? ' is' : 's are'} left out, as each row says.`);
  const rows = b.items.map((p) => ({
    label: p.name || 'Asset',
    value: !p.researchable ? (p.why || 'nothing to research') : p.open ? 'already queued or running' : (costWords(p.cost.usd) ?? 'not sized yet') + (p.kind === 'stock' ? ', stock' : ''),
  }));
  return { title: n ? `Research ${n} ticked asset${n === 1 ? '' : 's'}?` : 'Nothing to research', body: parts.join(' '), rows,
    confirm: n ? `Research ${n}` : 'Research', blocked: n === 0 };
}
