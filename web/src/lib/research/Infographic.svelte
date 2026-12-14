<!-- The coin page as an infographic: a summary dashboard, a numbered index, then one visual block for each section.
     Each block has one sentence, one drawing or chart, the figures, and the detail behind "Read the detail".
     All of this is the shared research, the same for every visitor. "Yours" follows it as a separate band.
     States use these words only: Holds, Close, Broken; A risk, Worth a look, Fine; thin, fair, strong.
     Nothing here names a stance, a cost or the method of the work. -->
<script lang="ts">
  import '$lib/styles/coinpage.css';
  import { onMount, type Snippet } from 'svelte';
  import type { Desk } from '$lib/desk';
  import { callStage, dd, ddt, dueLine, markedHead, markedLine, saidPast } from '$lib/desk';
  import Icon from '$lib/kit/Icon.svelte';
  import type { IconName } from '$lib/kit/icons';
  import type { CoinRead, Claim, Condition, Figure } from './read';
  import { creditOf, shortAddr } from './read';
  import { ART, bandViz, dial, fanViz, fit, priceChart, spark, usd, type PostState, type Way } from './iso';
  import { benchWord, big, bylineWords, noStance, plainGaps, readerLines, safeUrl, tidy } from './words';
  import Credit from './Credit.svelte';
  import { app } from '$lib/state/app.svelte';
  import { DIVE, dives } from './dives.svelte';

  let { read, d, yours }: { read: CoinRead; d: Desk; yours?: Snippet } = $props();

  const money = (n: number) => (n >= 1e9 ? `$${(n / 1e9).toFixed(2)} billion` : n >= 1e6 ? `$${(n / 1e6).toFixed(n >= 1e8 ? 0 : 1)} million` : `$${Math.round(n).toLocaleString('en-US')}`);
  /** True when a change rounds to zero at k decimals: printed 0.0% in ink, with no sign and no colour. */
  const flat = (n: number, k = 1) => +Math.abs(n).toFixed(k) === 0;
  const sign = (n: number, k = 1) => (flat(n, k) ? '' : n > 0 ? '+' : '−') + Math.abs(n).toFixed(k) + '%';
  const tone = (n: number) => (flat(n) ? '' : n >= 0 ? 'up' : 'dn');
  /** A figure with a true minus sign and no trailing zeros on a percentage: "−0.80%" is "−0.8%", "40.0%" is "40%". */
  const minus = (s: string) => s.replace(/^-/, '−').replace(/(\d)x\b/g, '$1 times').replace(/(?<![\d.])(\d+\.\d{2,})%/g, (_, n: string) => (Number(n) >= 10 ? Math.round(Number(n)) : Math.round(Number(n) * 10) / 10) + '%').replace(/(\d+)\.(\d*?)0+%/g, (_, i: string, f: string) => `${i}${f ? '.' + f : ''}%`);
  const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
  const PERIOD: Record<string, string> = { '24h': '24 hours', '7d': '7 days', '30d': '30 days', '90d': '90 days' };

  const sym = $derived(read.coin.symbol || d.symbol);
  const name = $derived(read.coin.name || d.name || sym);
  const OV = $derived(read.overview), OC = $derived(read.onchain), RS = $derived(read.research), TH = $derived(read.thesis), VAL = $derived(read.valuation), PR = $derived(read.price);
  const fg = (k: string): Figure | undefined => OV.figures.find((f) => f.key === k && f.display);
  const call = $derived(d.note?.call ?? null);
  /* The call's week: open, ended with no result yet (due), or marked. After the week every line about the call is in the past. */
  const stage = $derived(callStage(call));
  const over = $derived(stage !== 'open');
  const callDone = $derived(!call ? '' : stage === 'marked' ? markedLine(call) : stage === 'due' ? dueLine(call.due_at) : '');
  const saidNow = $derived(!call ? '' : over ? saidPast(call.said_words) : call.said_words);
  /* What the page may promise. A time or a "every day" is printed only where the core says the work still runs:
     the daily check (while the call runs or someone has the coin), the nightly check of the longer view, the daily read of the facts.
     Where it stopped, the page gives the date of the last one instead. */
  const old = (iso?: string | null) => !!iso && Date.now() - Date.parse(iso) > 36 * 3600e3;
  const latest = (xs: (string | null | undefined)[]) => xs.filter((x): x is string => !!x).sort((a, b) => Date.parse(b) - Date.parse(a))[0] ?? null;
  const checkedDaily = $derived(d.checked_daily !== false);
  const lastDaily = $derived(latest([d.last_check_at, ...TH.conditions.map((c) => c.checked_at)]));
  const WHY_DAILY = 'Mandate checks a coin every day while its call runs or someone has it in a wallet or on a list.';
  const stillChecked = $derived(over && checkedDaily);
  const lastLong = $derived(latest((RS.view.conditions ?? []).map((c) => c.checked_at)));
  const nightly = $derived((!!RS.view.next_check_at && Date.parse(RS.view.next_check_at) > Date.now()) || (!!lastLong && !old(lastLong)));
  const factsAt = $derived(read.sections.overview?.at ?? null);
  const factsOld = $derived(old(factsAt)), priceOld = $derived(old(PR.at));
  const factsDue = $derived(!!read.sections.overview?.due_at && Date.parse(read.sections.overview.due_at) > Date.now());
  /** The stamp carries its date once nothing checks the conditions any more. */
  const lastAny = $derived(latest([lastDaily, lastLong]));
  const stampDate = $derived(!checkedDaily && !nightly && lastAny ? ` as of ${dd(lastAny)}` : '');
  /** A new note in progress while this one still shows. */
  const writingNew = $derived(d.state === 'ready' && !!d.writing_since);
  const writingSlow = $derived(writingNew && Date.now() - Date.parse(d.writing_since as string) > 5 * 60_000);
  const gapLines = $derived(plainGaps(d.missing, read.record.gaps, sym));
  const bench = $derived(benchWord(call?.benchmark ?? RS.view.benchmark ?? TH.benchmark));
  const price = $derived(PR.usd ?? fg('price')?.value ?? null);
  const ch = $derived(PR.change_pct);

  /* The conditions: the daily ones and the longer view's, both from the same read. */
  const daily = $derived(TH.conditions);
  const longer = $derived(RS.view.conditions ?? []);
  const posts = $derived<PostState[]>([
    ...daily.map((c): PostState => (c.status === 'broken' ? 'broken' : c.status === 'close' ? 'close' : !c.checked_at && !c.readings.length ? 'wait' : c.status === 'unknown' ? 'unknown' : 'ok')),
    ...longer.map((c): PostState => (c.status === 'broken' ? 'broken' : c.status === 'close' ? 'close' : !c.checked_at ? 'wait' : c.status === 'unknown' ? 'unknown' : 'ok'))
  ]);
  const nAll = $derived(daily.length + longer.length);
  const stamp = $derived<'holds' | 'close' | 'broken'>(
    read.conditions?.state === 'broken' || TH.state === 'broken' || posts.includes('broken') ? 'broken' : TH.state === 'close' || posts.includes('close') ? 'close' : 'holds'
  );
  const STAMP = { holds: 'Holds', close: 'Close', broken: 'Broken' };
  const nBroken = $derived(posts.filter((p) => p === 'broken').length), nClose = $derived(posts.filter((p) => p === 'close').length);
  const nUnknown = $derived(posts.filter((p) => p === 'unknown').length);
  const verdictLine = $derived(
    stamp === 'holds' && nUnknown ? `${nAll - nUnknown} of ${nAll} conditions hold. Mandate could not tell for ${['', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine'][nUnknown] ?? nUnknown} at the last check.` :
    stamp === 'holds' ? (nAll === 1 ? 'The one condition holds.' : `All ${nAll} conditions hold.`) : stamp === 'close' ? `${nClose} of ${nAll} conditions ${nClose === 1 ? 'is' : 'are'} close to breaking.` : `${nBroken} of ${nAll} conditions ${nBroken === 1 ? 'is' : 'are'} broken.`
  );

  /* The tile shows the verdict's first sentence as its headline, and the rest below it. */
  const verdictHead = $derived(verdictLine.replace(/^(.*?\.)\s.*$/, '$1'));
  const verdictMore = $derived(verdictLine.slice(verdictHead.length).trim());

  /* the longer view */
  /* A case's drawing follows its end against the benchmark, not its name. A middle case can end behind. */
  const WAY: Record<string, string> = { ahead: 'Ahead', level: 'Level', behind: 'Behind' };
  const TONE: Record<string, string> = { ahead: 'bull', level: 'base', behind: 'bear' };
  const outcomeOf = (w: { name: string; outcome?: string | null }) => w.outcome ?? ({ bull: 'ahead', base: 'level', bear: 'behind' } as Record<string, string>)[w.name] ?? 'level';
  const ways = $derived(['bull', 'base', 'bear'].map((n) => RS.ways.find((w) => w.name === n)).filter((w): w is NonNullable<typeof w> => !!w && w.chance != null));
  const fanWays = $derived<Way[]>(ways.map((w) => ({ name: TONE[outcomeOf(w)], chance: w.chance ?? 0, move: w.move_pct ?? 0 })));
  const chances = $derived.by(() => {
    const c = RS.view.chances;
    if (c) return c;
    const sum = (o: string) => ways.filter((w) => outcomeOf(w) === o).reduce((a, w) => a + (w.chance ?? 0), 0);
    return { ahead: sum('ahead'), level: sum('level'), behind: sum('behind') };
  });
  const viewWord = $derived(({ level: 'Level with', ahead: 'Ahead of', behind: 'Behind' } as Record<string, string>)[RS.view.direction ?? ''] ?? '');
  const days = $derived(RS.view.horizon_days ?? ways[0]?.horizon_days ?? null);
  const band = $derived(RS.view.band_points ?? null);
  let narrow = $state(false);
  let noImg = $state(false);

  /* the evidence */
  const CL = $derived(RS.claims);
  const isLess = (c: Claim) => c.challenge?.outcome === 'less_weight';
  const nFor = $derived(RS.balance.supporting), nAg = $derived(RS.balance.contradicting);
  /* The effect of a claim on the score. A claim about a risk always takes points off, even with an unopened source. */
  const effectOf = (c: Claim) => c.effect ?? (!c.counted ? 'none' : c.supports ? 'adds' : 'against');
  const EFFECT = ['adds', 'against', 'takes_off', 'none'];
  const nOut = $derived(CL.filter((c) => effectOf(c) === 'none').length), nOff = $derived(CL.filter((c) => effectOf(c) === 'takes_off').length), nLess = $derived(CL.filter((c) => effectOf(c) !== 'none' && isLess(c)).length);
  const riskClaims = $derived(CL.filter((c) => effectOf(c) === 'takes_off'));
  const squares = $derived([...CL].sort((a, b) => EFFECT.indexOf(effectOf(a)) - EFFECT.indexOf(effectOf(b)) || Number(isLess(a)) - Number(isLess(b))));
  const topClaims = (sup: boolean) => {
    const first = sup ? RS.balance.strongest_for : RS.balance.strongest_against;
    const rest = CL.filter((c) => effectOf(c) === (sup ? 'adds' : 'against') && c.id !== first?.id).sort((a, b) => Number(isLess(a)) - Number(isLess(b)));
    return [CL.find((c) => c.id === first?.id && effectOf(c) === (sup ? 'adds' : 'against')), ...rest].filter((c): c is Claim => !!c).slice(0, 3);
  };
  const score = $derived(RS.strength.score);
  const strengthWord = $derived(RS.strength.word ? cap(RS.strength.word) : score == null ? '' : score < 40 ? 'Thin' : score < 70 ? 'Fair' : 'Strong');
  const parts = $derived([...RS.strength.parts].sort((a, b) => b.points - a.points || b.max - a.max));
  const partMax = $derived(Math.max(1, ...parts.map((p) => p.max)));
  const empty = $derived(RS.strength.parts.filter((x) => !x.points).slice(0, 4).map((x) => x.label.toLowerCase()));
  const srcs = $derived(read.record.sources.filter((x) => x.kind !== 'news' || x.opened));
  const risks = $derived([...RS.risks].filter((x) => readerLines([x.text]).length).sort((a, b) => Number(b.severity === 'high') - Number(a.severity === 'high')));
  const risk1 = $derived(
    risks.slice(0, 3).map((x) => {
      const t = tidy(readerLines([x.text])[0]), i = t.search(/ with | regarding /);
      return { head: (i > 0 ? t.slice(0, i) : t).replace(/\.$/, ''), sub: i > 0 ? t.slice(i + 1).replace(/\.$/, '') : '', high: x.severity === 'high' };
    })
  );
  const questions = $derived(readerLines(RS.open_questions));

  /* valuation */
  const fair = $derived(VAL.fair_value_usd), lowU = $derived(VAL.low_usd), highU = $derived(VAL.high_usd);
  const hasVal = $derived(VAL.valued !== false && fair != null && lowU != null && highU != null && price != null && highU > lowU);
  /* No value yet: the line says why. The cases, bases and peers still show when the research has them. */
  const noVal = $derived(VAL.valued === false);
  /* The summary, method lines and comparisons show only for a coin without the valuation cases. */
  const newVal = $derived(VAL.valued != null);
  const vCases = $derived((VAL.cases ?? []).filter((c) => c.display || c.target_usd != null));
  const vBases = $derived((VAL.bases ?? []).filter((b) => b.display));
  const vPeers = $derived(VAL.peers?.coins ?? []);
  /** The deep dive that this page shows: the dive that the research came from. */
  const shownDive = (v: { finished_at: string | null }) => !!v.finished_at && !!RS.written_at && Math.abs(Date.parse(v.finished_at) - Date.parse(RS.written_at)) < 60000;
  const caseLabel = (name: string, or: string) => vCases.find((c) => c.name === name)?.label || or;
  /** A valuation sentence with its prices rounded like the picture: "$0.1646" is "$0.16". */
  const priced = (t: string) => tidy(t).replace(/\$(\d+\.\d+)(?!\d)/g, (_, n: string) => usd(Number(n))).replace(/\babout (\$[\d.,]+) against \1 (when this was written|today)/g, 'about $1, the same as the price $2');
  const times = (v: number | null) => (v == null ? '' : `${v >= 10 ? v.toFixed(0) : v.toFixed(2).replace(/\.?0+$/, '')} times`);
  const at = (v: number) => (hasVal ? Math.max(0, Math.min(100, ((v - (lowU as number)) / ((highU as number) - (lowU as number))) * 100)).toFixed(1) : '0');
  const gap = $derived(VAL.gap_pct);
  /* The word is about the price. A fair value below the price puts the price above it. */
  const vWord = $derived(({ fair: 'Close to fair value', cheap: 'Below fair value', dear: 'Above fair value' } as Record<string, string>)[VAL.word ?? ''] ?? (gap == null ? 'Fair value' : Math.abs(gap) < 10 ? 'Close to fair value' : gap < 0 ? 'Above fair value' : 'Below fair value'));
  const stepOn = $derived(vWord === 'Close to fair value' ? 2 : vWord === 'Above fair value' ? ((gap ?? 0) < -50 ? 0 : 1) : vWord === 'Below fair value' ? ((gap ?? 0) > 50 ? 4 : 3) : -1);

  /* holders */
  const chk = $derived([...OC.checks].sort((a, b) => ['risk', 'look', 'unknown', 'ok'].indexOf(a.level) - ['risk', 'look', 'unknown', 'ok'].indexOf(b.level)));
  const nRisk = $derived(OC.checks.filter((c) => c.level === 'risk').length), nLook = $derived(OC.checks.filter((c) => c.level === 'look').length);
  const LV: Record<string, [string, string, IconName]> = { risk: ['A risk', 'bad', 'cross'], look: ['Worth a look', 'look', 'warn'], ok: ['Fine', 'ok', 'check'], unknown: ['Not known', '', 'dash'] };
  const HT = $derived(OC.holders.top.slice(0, 10));
  const top10 = $derived(OC.holders.top10_share);
  const two = $derived(HT.length > 1 ? HT[0].share + HT[1].share : null);
  const tower = $derived(top10 != null && two != null && top10 >= two ? ([['Everyone else', 100 - top10, 'g'], ['The next 8 wallets', top10 - two, 'o'], ['The 2 largest wallets', two, 'c']] as [string, number, 'g' | 'o' | 'c'][]) : null);
  const c10 = $derived(daily.find((c) => c.measure === 'top10_share' && c.limit != null && c.now != null) ?? null);
  const htr = $derived(OC.holders.trend.length > 2 ? OC.holders.trend : (OC.figures.find((f) => f.key === 'holders')?.trend ?? []));
  const pm = $derived(OC.figures.find((f) => f.key === 'pool_money' && f.display));

  /* community */
  const social = $derived(read.record.social.filter((f) => f.display));
  const members = $derived(social.find((f) => /discord/i.test(f.label) && !/online/i.test(f.label))), online = $derived(social.find((f) => /discord/i.test(f.label) && /online/i.test(f.label)));
  const per = $derived(members?.value && online?.value ? Math.round(members.value / online.value) : null);

  const news = $derived(read.recent.filter((x) => x.kind === 'news' && x.text).slice(0, 6));

  const socialSay = $derived.by(() => {
    const t = d.checks.social?.reason ?? '';
    return /nothing out of line/i.test(t) ? (factsOld ? 'Nothing out of line in the numbers Mandate last read.' : 'Nothing out of line in the numbers Mandate reads every day.') : t;
  });

  /* timeline */
  const longNext = $derived(RS.view.next_check_at ?? null);
  const coming = $derived(
    ([[longNext && longer.length ? longNext : null, 'The longer view’s conditions are checked', ''], [read.next_refresh_at, factsDue && checkedDaily ? 'The facts are read again and the daily conditions checked' : factsDue ? 'The facts are read again' : 'The daily conditions are checked', ''], [call?.due_at ?? null, 'The call is marked right or wrong', 'It goes on the Record either way.']] as [string | null, string, string][])
      .filter((x): x is [string, string, string] => !!x[0] && Date.parse(x[0]) > Date.now())
      .sort((a, b) => Date.parse(b[0]) - Date.parse(a[0]))
  );
  const past = $derived([...read.record.history].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)));

  /* The price chart shows one period at a time. It shows the band where a condition breaks, if known. */
  let range = $state('30d');
  const ranges = $derived(PR.ranges.filter((k) => (PR.series[k]?.length ?? 0) > 1));
  const rg = $derived(ranges.includes(range) ? range : (ranges[0] ?? ''));
  const floor = $derived(PR.floor?.usd ?? null);
  const chart = $derived(rg ? priceChart(PR.series[rg], { sym, period: PERIOD[rg] ?? rg, floor, label: (t) => (rg === '24h' ? String(new Date(t).getUTCHours()).padStart(2, '0') + ':00' : dd(new Date(t).toISOString())) }) : '');

  /* A gauge for one condition: the limit, the side that breaks it, and the figure. */
  function gaugeOf(lim: number, now: number, below: boolean) {
    const span = Math.abs(now - lim) || Math.abs(lim) * 0.2 || 1, lo = Math.min(lim, now) - span * 0.6, hi = Math.max(lim, now) + span * 0.6;
    const pos = (v: number) => Math.max(2, Math.min(98, ((v - lo) / (hi - lo)) * 100));
    const pl = pos(lim), pn = pos(now), side = (p: number) => (p < 30 ? 'le' : p > 70 ? 'ri' : '');
    return { pl, pn, bad: below ? `left:0;width:${pl}%` : `left:${pl}%;right:0`, ls: side(pl), ns: side(pn) };
  }
  /** A condition's limit and figure on one scale, with the words for each. Before the first check, the figure is from the view. */
  function gaugeFor(c: Condition) {
    const was = c.status === 'unknown' && !c.checked_at && c.value_when_written != null;
    const now = was ? c.value_when_written : c.now, shown = was ? c.value_when_written_display : c.now_display;
    if (c.kind === 'news' || c.limit == null || now == null || !c.limit_display) return null;
    const below = c.direction !== 'below';
    return { ...gaugeOf(c.limit, now, below), limTxt: `breaks ${below ? 'below' : 'above'} ${minus(c.limit_display)}`, nowTxt: was ? `${minus(shown)} when written` : !checkedDaily && c.checked_at ? `${minus(shown)} on ${dd(c.checked_at)}` : `now ${minus(shown)}`, was };
  }
  const WT: Record<string, [string, string]> = { fatal: ['Must hold', 'must'], must_hold: ['Must hold', 'must'], structural: ['Structural', ''], watch: ['Watch', ''] };

  /** The state word of a longer-view condition with no check yet: tonight, or the day of its first check. */
  const firstCheck = $derived(!longNext ? 'First check to come' : new Date(longNext).toISOString().slice(0, 10) === new Date().toISOString().slice(0, 10) ? 'First check tonight' : `First check ${dd(longNext)}`);
  /** The words under a longer-view condition's state. A broken condition says when, and why or what happened since. */
  const longLine = (c: (typeof longer)[number], st: string) => {
    const checked = c.checked_at ? `Checked ${ddt(c.checked_at)}.` : longNext ? `First check ${ddt(longNext)}.` : 'Not checked yet.';
    if (st === 'wait') return longNext ? `Checked every night from ${dd(longNext)}.` : checked;
    if (st === 'unknown') return c.line || checked;
    if (c.broken_at) {
      const same = !c.checked_at || Math.abs(Date.parse(c.checked_at) - Date.parse(c.broken_at)) < 60e3;
      const n = c.streak || c.needed;
      if (st === 'broken' && same) return `Broke ${ddt(c.broken_at)}${n ? `, after ${n} ${n === 1 ? 'check' : 'checks in a row'} outside its limit` : ''}.`;
      if (st === 'broken') return `Broke ${ddt(c.broken_at)}. Still broken at the check on ${ddt(c.checked_at!)}.`;
      if (c.back_at) return `Broke ${ddt(c.broken_at)}. Back inside its limit since ${ddt(c.back_at)}.`;
      if (c.checked_at && !same) return `Broke ${ddt(c.broken_at)}. Back inside its limit at the check on ${ddt(c.checked_at)}.`;
    }
    return checked + (c.needed ? ` It breaks after ${c.needed} ${c.needed === 1 ? 'check' : 'checks in a row'}.` : '');
  };

  /* Section sentences are templates over the fields. With nothing to say, a sentence is left out and the picture leads. */
  /** A part with no text yet: in progress, to come, stopped, or not requested. Its own line says which. */
  const pend = (k: 'research' | 'valuation') => {
    const p = read.sections[k];
    return p && p.state !== 'ready' && p.line ? p : null;
  };
  /** The line for a part with no text yet. A late part says so, and never shows a past time. */
  const pendLine = (k: 'research' | 'valuation') => {
    const p = pend(k);
    if (!p) return '';
    return p.state === 'gathering' && p.due_at && Date.parse(p.due_at) < Date.now() ? 'Taking longer than expected. This page fills in when it is written.' : p.line;
  };
  /* Nobody asked for this coin's deep dive. Yours offers the request. */
  const neverAsked = $derived(!ways.length && read.sections.research?.state === 'none');
  $effect(() => { if (neverAsked) dives.ask(); });
  const line = (k: string) => noStance((read.sections as Record<string, { line?: string }>)[k]?.line ?? '');
  const rank = $derived(fg('rank')?.value ?? null);
  const storyWhat = $derived(OV.kind ? `${sym} is ${/^[aeiou]/i.test(OV.kind) ? 'an' : 'a'} ${OV.kind.toLowerCase()}${rank ? `, number ${rank} of all coins by size` : ''}.` : '');
  const storyPrice = $derived.by(() => {
    const a = ch['24h'], b = ch['30d'], s = PR.vs_sol_pct?.['30d'];
    if (a == null || b == null) return '';
    const both = a >= 0 === b >= 0;
    return `${a >= 0 ? 'Up' : 'Down'} ${Math.abs(a).toFixed(0)}% in 24 hours${both ? ' and' : ','} ${both ? '' : 'still '}${b >= 0 ? 'up' : 'down'} ${Math.abs(b).toFixed(0)}% over 30 days${s != null && sym !== 'SOL' ? `, and ${s >= 0 ? 'ahead of' : 'behind'} SOL over the month` : ''}.`;
  });
  const storyCall = $derived(!call ? verdictLine : over ? callDone : `${call.said_words}. ${nAll === 1 ? 'One condition says' : `${nAll} conditions say`} when to stop believing that.`);
  const storyView = $derived(
    (RS.view.line || '') + (RS.view.direction !== 'level' ? '' : chances.behind > chances.ahead ? ' Falling behind is more likely than pulling ahead.' : chances.ahead > chances.behind ? ' Pulling ahead is more likely than falling behind.' : '')
  );
  const storyEvidence = $derived(`${CL.length} ${CL.length === 1 ? 'claim' : 'claims'} from ${srcs.length} ${srcs.length === 1 ? 'source' : 'sources'}. ${nFor} count for ${sym}, ${nAg} against${nOff ? `, ${nOff} ${nOff === 1 ? 'is about a risk' : 'are about risks'}` : ''}${nOut ? `, ${nOut} could not be counted` : ''}.`);
  const storyValue = $derived(hasVal ? `${vWord}: about ${usd(fair as number)}${usd(fair as number) === usd(price as number) ? ', the same as the price today' : ` against ${usd(price as number)} today`}.${((highU as number) - (lowU as number)) / (fair as number) > 0.5 ? ' The range around it is wide.' : ''}` : '');
  const storyHolders = $derived(
    OC.holders.count != null
      ? `${OC.holders.count.toLocaleString('en-US')} wallets hold ${sym}${two != null && two >= 40 ? `, but two of them hold ${two > 45 && two < 55 ? 'nearly half' : two.toFixed(0) + '%'} of it` : top10 != null ? `; the 10 largest hold ${top10.toFixed(0)}% of it` : ''}.`
      : ''
  );
  const storyCrowd = $derived(per ? `About 1 in ${per} Discord members is online.` : social[0] ? `${social[0].label}: ${social[0].display}.` : '');
  const storyTime = $derived(over ? callDone : call?.due_at ? `The call is marked right or wrong on ${dd(call.due_at)}.` : '');

  /* The index: the section on screen, the position on the page, and the strip after the dashboard scrolls away. */
  const has = $derived({
    what: !!(OV.profile.text || OV.figures.length), price: !!rg, conditions: nAll > 0 || !!call, view: ways.length > 0 || !!pend('research'), evidence: CL.length > 0, valuation: hasVal || (noVal && (!!VAL.line || vCases.length > 0)) || (!!pend('valuation') && !pend('research')),
    holders: OC.checks.length > 0 || HT.length > 0, community: social.length > 0 || !!d.checks.news?.reason || news.length > 0, timeline: past.length + coming.length > 0, sources: srcs.length > 0 || read.record.find_it.length > 0
  });
  const SECS = $derived(
    ([['what', 'What it is', ''], ['price', 'Price', ''], ['conditions', 'The call and its conditions', stamp === 'broken' ? 'bad' : stamp === 'close' ? 'look' : ''], ['view', 'The longer view', ''], ['evidence', 'The evidence', score != null && score < 40 ? 'look' : ''], ['valuation', 'Valuation', ''], ['holders', 'Holders and safety', nRisk ? 'bad' : nLook ? 'look' : ''], ['community', 'Community and news', ''], ['timeline', 'Timeline', ''], ['sources', 'Sources and links', '']] as [keyof typeof has, string, string][]).filter((s) => has[s[0]])
  );
  const no = (id: string) => SECS.findIndex((s) => s[0] === id) + 1;
  let root = $state<HTMLElement>(), dashEl = $state<HTMLElement>(), idxEl = $state<HTMLElement>();
  let stripOn = $state(false), readPct = $state(0), cur = $state('');
  onMount(() => {
    const onScroll = () => {
      narrow = innerWidth < 860;
      stripOn = !!dashEl && dashEl.getBoundingClientRect().bottom < 60;
      readPct = Math.max(0, Math.min(1, scrollY / Math.max(1, document.documentElement.scrollHeight - innerHeight)));
      let now = '';
      for (const [id] of SECS) if ((document.getElementById(id)?.getBoundingClientRect().top ?? Infinity) < 160) now = id;
      // Inside Yours, the index marks Yours, not the last section.
      if ((document.getElementById('yours')?.getBoundingClientRect().top ?? Infinity) < 200 || innerHeight + scrollY >= document.documentElement.scrollHeight - 4) now = 'yours';
      if (now !== cur) {
        cur = now;
        if (innerWidth <= 1080 && idxEl) {
          const a = idxEl.querySelector<HTMLElement>(`a[href="#${now}"]`);
          if (a) idxEl.scrollTo({ left: now === 'yours' ? idxEl.scrollWidth : a.offsetLeft - 16 });
        }
      }
    };
    addEventListener('scroll', onScroll, { passive: true });
    addEventListener('resize', onScroll, { passive: true });
    onScroll();
    return () => (removeEventListener('scroll', onScroll), removeEventListener('resize', onScroll));
  });
</script>

{#snippet tocome()}
  <div class="tocome">
    <div><Icon name="pulse" /><b>Three cases</b><span>Where the coin may end in 90 days</span></div>
    <div><Icon name="list" /><b>The evidence</b><span>Every claim and its source</span></div>
    <div><svg class="ic" viewBox="0 0 16 16" aria-hidden="true"><path d="M1 8h14" /><path d="M5.5 5.5 8 8l-2.5 2.5L3 8z" fill="currentColor" /><circle cx="11.5" cy="8" r="1.6" fill="currentColor" /></svg><b>Valuation</b><span>The price against fair value</span></div>
  </div>
{/snippet}

{#snippet gauge(g: { pl: number; pn: number; bad: string; ls: string; ns: string; limTxt: string; nowTxt: string; was: boolean })}
  <div class="gauge" role="img" aria-label="{g.nowTxt}; {g.limTxt}"><span class="trk"></span><span class="bad" style={g.bad}></span><span class="lim" style="left:{g.pl}%"></span><span class="now" class:was={g.was} style="left:{g.pn}%"></span><em class={g.ls} style="left:{g.pl}%">{g.limTxt}</em><em class="n {g.ns}" style="left:{g.pn}%">{g.nowTxt}</em></div>
{/snippet}
{#snippet fig(f: Figure | undefined, sub?: string)}
  {#if f}<div class="fig"><p class="l">{f.label}</p><p class="v">{f.display}</p><p class="s">{cap(sub ?? f.sub)}</p></div>{/if}
{/snippet}
{#snippet head(id: string, title: string, by: string)}
  <header><span class="n">{no(id)}</span><h2 id="h-{id}">{title}</h2>{#if by}<span class="by">{by}</span>{/if}</header>
{/snippet}
{#snippet claimLi(c: Claim, risk = false)}
  <li><Icon name={risk ? 'warn' : c.supports ? 'check' : 'dash'} cls={risk ? 'warn' : ''} /><span>{tidy(c.text)} {#if safeUrl(c.source?.url)}<a href={safeUrl(c.source.url)} target="_blank" rel="noopener noreferrer">{c.source.name}</a>{:else if c.source?.name}<span class="faint">{c.source.name}</span>{/if}</span></li>
{/snippet}

<div class="cp" bind:this={root} use:fit>
  <header class="chead">
    <div><div class="who"><span class="coin" aria-hidden="true">{#if safeUrl(read.coin.image) && !noImg}<img src={safeUrl(read.coin.image)} alt="" onerror={() => (noImg = true)} />{:else}{sym.slice(0, 4)}{/if}</span><div>
      <h1>{name}<small>{sym}</small></h1>
      <p class="byline"><span>{bylineWords(read.built_at, read.next_refresh_at) || 'Research'}</span>{#if factsOld}<span>Facts last read {ddt(factsAt)}</span>{/if}<span>The same for everyone who opens {sym}</span></p>
    </div></div></div>
    <div class="acts"><a class="btn sm" href="#yours"><Icon name="wallet" />Yours</a></div>
  </header>

  <section class="dash" aria-label="{sym} at a glance" bind:this={dashEl}>
    {#if nAll}
      <div class="tile t-verdict" style={stamp === 'close' ? 'background:var(--amber-wash)' : stamp === 'broken' ? 'background:var(--red-wash)' : ''}>
        <span class="lab">What would prove it wrong</span><p style="margin-top:14px"><span class="stamp {stamp === 'holds' ? '' : stamp}">{STAMP[stamp]}{stampDate}</span></p>
        <p class="big">{verdictHead}</p><p class="sub" style="max-width:24ch">{verdictMore ? `${verdictMore} ` : ''}{checkedDaily ? `${daily.length} checked every day` : lastDaily ? `${daily.length} last checked ${dd(lastDaily)}` : `${daily.length} not checked yet`}{longer.length ? `, ${longer.length} on the longer view` : ''}.</p>
        <a class="go" href="#conditions">See each condition</a><span class="art" aria-hidden="true">{@html ART.verdict(stamp === 'holds')}</span>
      </div>
    {/if}
    {#if call}
      <div class="tile t-call"><span class="lab">The call, for 7 days</span>
        <div class="withdial"><div><p class="big">{saidNow}</p>{#if stage === 'marked' && call.result}<p class="sub">{markedHead(call.result)}.</p>{:else if stage === 'due'}<p class="sub">{dueLine(call.due_at)}</p>{:else if call.due_at}<p class="sub">Marked right or wrong on {dd(call.due_at).replace(' ', '\u00a0')}.</p>{/if}{#if writingNew}<p class="sub" role="status">A new note is being written now.</p>{/if}</div>{@html dial(call.confidence, call.confidence + '%', 'How sure', 'green')}</div>
        {#if call.band_points}<div class="band5">{@html bandViz(call.band_points, sym, bench, call.said, call.result?.points ?? null)}</div>{/if}
      </div>
    {/if}
    {#if price != null}
      <div class="tile t-price"><span class="lab">Price{priceOld ? `, read ${dd(PR.at)}` : ''}</span><p class="num">{usd(price)}<span class="vh"> US dollars</span></p>
        {#if PR.series['30d']?.length > 1}<div style="margin-top:6px">{@html spark(PR.series['30d'].map((p) => p.v), 300, 44)}</div>{/if}
        <div class="moves">{#each ['24h', '7d', '30d', '90d'].filter((k) => ch[k] != null) as k (k)}<div class={tone(ch[k] as number)}>{PERIOD[k]}<b>{sign(ch[k] as number)}</b></div>{/each}</div>
        {#if PR.vs_sol_pct?.['7d'] != null && PR.vs_sol_pct?.['30d'] != null && sym !== 'SOL'}<p class="sub">Against SOL: {sign(PR.vs_sol_pct['7d'])} over 7 days, {sign(PR.vs_sol_pct['30d'])} over 30 days.</p>{/if}
      </div>
    {/if}
    {#if ways.length}
      <div class="tile t-view"><span class="lab">The longer view{days ? `, ${days} days` : ''}</span>
        {#if viewWord}<p class="big" style="font-size:23px">{viewWord} {benchWord(RS.view.benchmark)}</p>{/if}
        <div class="mini3">{#each ['ahead', 'level', 'behind'] as const as o (o)}<div class={TONE[o]}><span>{WAY[o]}</span><i style="width:{chances[o]}%"></i><b>{chances[o]}%</b></div>{/each}</div>
        {#if RS.view.confidence != null}<p class="sub">How sure{days ? `, over ${days} days` : ''}: {RS.view.confidence}%.</p>{/if}
        {#if d.researched_again?.line}<p class="sub">{d.researched_again.line}</p>{/if}
        <a class="go" href="#view">See the three cases</a>
      </div>
    {:else if pend('research')}
      <div class="tile t-view wide" style="--w:{12 - ((risk1.length || nRisk || nLook) ? 3 : 0) - (hasVal ? 3 : 0)}" aria-busy={pend('research')?.state === 'gathering'}><span class="lab">The longer view</span>
        <p class="big" style="font-size:21px;max-width:44ch">{pendLine('research')}</p>
        {@render tocome()}
        <p class="go">{#if neverAsked}{#if !dives.open}<span style="font-weight:400">{dives.line}</span>{:else if app.signedIn}<a href="#yours">Research it now in Yours</a>{:else}<button class="lk" onclick={() => app.openSignIn()}>{DIVE.signIn}</button>{/if}<span aria-hidden="true">&nbsp;·&nbsp;</span>{/if}<a href="#view">What the longer view is</a></p>
      </div>
    {/if}
    {#if hasVal}
      <div class="tile t-value"><span class="lab">Fair value</span>
        <p class="big" style="font-size:23px">{usd(fair as number)} <small style="font:400 14px var(--sans);color:var(--ink-2)">against {usd(price as number)} today</small></p>
        <div class="rng"><span class="bar"></span><span class="fv" style="left:{at(fair as number)}%"></span><span class="px" style="left:{at(price as number)}%"></span></div>
        <div class="rngl"><span>{usd(lowU as number)}</span><span>{usd(highU as number)}</span></div>
        {#if gap != null}<p class="sub">{vWord}: fair value is {Math.abs(gap).toFixed(0)}% {gap < 0 ? 'under' : 'over'} the price.</p>{/if}
        <a class="go" href="#valuation">See the valuation</a>
      </div>
    {/if}
    {#if score != null}
      <div class="tile t-ev"><span class="lab">Evidence</span>
        <div class="withdial" style="grid-template-columns:112px minmax(0,1fr);align-items:center;margin-top:8px">{@html dial(score, String(Math.round(score)), 'of 100', score < 40 ? 'amber-line' : 'ink')}<div><p class="big" style="font-size:23px;margin:0">{strengthWord}</p><p class="sub">{CL.length} claims, {nFor + nAg} counted.</p></div></div>
        {#if empty.length}<p class="sub">Nothing found yet on: {empty.join(', ')}.</p>{/if}
        <a class="go" href="#evidence">See where it is thin</a>
      </div>
    {/if}
    {#if risk1.length || nRisk || nLook}
      <div class="tile t-risk"><span class="lab">Key risks</span>
        <ul class="risks1">{#if !risk1.length}{#each chk.filter((c) => c.level === 'risk' || c.level === 'look').slice(0, 3) as c (c.key)}<li><Icon name="warn" /><span>{#if c.level === 'risk'}<span class="sev high">A risk</span>{/if}{c.label}<small>{minus(c.value)}</small></span></li>{/each}{/if}{#each risk1 as k, i (i)}<li><Icon name="warn" /><span>{#if k.high}<span class="sev high">High</span>{/if}{k.head}{#if k.sub}<small>{k.sub}</small>{/if}</span></li>{/each}</ul>
        {#if nRisk || nLook}<a class="go" href="#holders">{nRisk ? `${nRisk} on-chain ${nRisk === 1 ? 'check is' : 'checks are'} a risk${nLook ? `, ${nLook} worth a look` : ''}` : `${nLook} on-chain ${nLook === 1 ? 'check is' : 'checks are'} worth a look`}</a>{/if}
      </div>
    {/if}
  </section>
  <div class="credits"><Credit kind="price" /><Credit kind="onchain" /></div>

  <div class="strip" class:on={stripOn} aria-hidden={!stripOn}>
    <div class="in"><b>{sym}</b>{#if price != null}<span class="num">{usd(price)}</span>{/if}{#if priceOld}<span class="muted">read {dd(PR.at)}</span>{:else if ch['24h'] != null}<span class="num {tone(ch['24h'])}">{sign(ch['24h'])} in 24 hours</span>{/if}{#if nAll}<span class="stamp sm {stamp === 'holds' ? '' : stamp}">{STAMP[stamp]}{stampDate}</span>{/if}{#if call}<span class="muted">{stage === 'marked' && call.result ? `Call m${markedHead(call.result).slice(1)}` : stage === 'due' ? `The call's week ended on ${dd(call.due_at)}` : `${call.said_words}, ${call.confidence}% sure`}</span>{/if}<a class="sp" href="#yours" tabindex={stripOn ? 0 : -1}>Yours</a></div>
    <span class="meter" style="width:{(readPct * 100).toFixed(1)}%"></span>
  </div>

  <div class="lay">
    <aside class="idx" aria-label="On this page" bind:this={idxEl}><nav>
      <p class="h2">On this page</p>
      <ol>{#each SECS as [id, l, st], i (id)}<li><a href="#{id}" class:cur={cur === id} aria-current={cur === id ? 'true' : undefined}><span class="n">{i + 1}</span><span>{l}</span>{#if st}<span class="st {st}" title={st === 'bad' ? 'Holds a risk' : 'Worth a look'}></span>{:else}<span></span>{/if}</a></li>{/each}</ol>
      <div class="mine" class:cur={cur === 'yours'}><a href="#yours" aria-current={cur === 'yours' ? 'true' : undefined}><Icon name="wallet" /><span>Yours</span></a></div>
      <p class="read"><i><b style="width:{(readPct * 100).toFixed(1)}%"></b></i><span>{readPct < 0.02 ? 'Start of the page' : `${Math.round(readPct * 100)}% read`}</span></p>
    </nav></aside>

    <div>
      {#if has.what}
        <section class="blk" id="what" aria-labelledby="h-what">
          {@render head('what', 'What it is', read.sections.overview?.at ? `Read ${ddt(read.sections.overview.at)}` : '')}
          <div class="hero2"><div>
            {#if storyWhat || line('overview')}<p class="story">{storyWhat || line('overview')}</p>{/if}
            {#if OV.profile.text}<p class="say">{OV.profile.text} {#if OV.profile.source}<span class="faint">From {#if safeUrl(OV.profile.source.url)}<a href={safeUrl(OV.profile.source.url)} target="_blank" rel="noopener noreferrer">{OV.profile.source.name}</a>{:else}{OV.profile.source.name}{/if}</span>{/if}</p>{/if}
            {#if OV.kind || OV.categories.length}<p class="tags">{#if OV.kind}<span>{OV.kind}</span>{/if}{#each OV.categories.slice(0, 7) as c (c)}<span>{c}</span>{/each}</p>{/if}
          </div><div class="art">{@html ART.hub(OV.categories.length, sym)}</div></div>
          <div class="figs4">
            {@render fig(fg('market_cap'))}
            {@render fig(fg('fdv'), fg('fdv')?.value && fg('market_cap')?.value ? ((fg('fdv')?.value as number) / (fg('market_cap')?.value as number)).toFixed(1) + ' times the market cap' : undefined)}
            {@render fig(fg('volume_24h'), fg('volume_24h')?.value && fg('market_cap')?.value ? (((fg('volume_24h')?.value as number) / (fg('market_cap')?.value as number)) * 100).toFixed(1) + '% of the market cap' : undefined)}
            {@render fig(fg('tvl'), fg('tvl') ? 'From ' + fg('tvl')?.source : undefined)}
          </div>
          {#if OV.figures.some((f) => creditOf(f.source) === 'market')}<Credit kind="market" />{/if}
          <div class="grid2">
            {#if fg('supply_out')?.value != null}
              {@const out = fg('supply_out')?.value as number}
              <div class="panel"><h3>Supply: what is out and what is locked</h3><div style="display:grid;place-items:center;margin-top:10px">{@html ART.supply(out, sym)}</div><p style="color:var(--ink-2);font-size:14px;margin-top:8px">{out.toFixed(0)}% of all {sym} is out. The rest is locked or not yet released, and will come out later.</p></div>
            {/if}
            <div>
              {#if fg('ath')?.value && price != null}
                {@const ath = fg('ath') as Figure}
                <div class="panel" style="margin-top:0"><h3>Against its highest price ever</h3>
                  <div class="ath"><span class="bar"><i style="width:{Math.min(100, (price / (ath.value as number)) * 100).toFixed(1)}%"></i></span><em style="left:0;top:0"><b>{usd(price)}</b> today</em><em style="right:0;top:0"><b>{ath.display}</b> {ath.sub.replace(/^reached on /, 'on ').replace(/;.*/, '')}</em><em style="left:0;top:40px">{cap(ath.sub.replace(/^.*; /, '').replace(/^today's price is /, ''))}</em></div>
                </div>
              {/if}
              {#if fg('fees_30d')?.value && fg('revenue_30d')?.value != null}
                {@const fees = fg('fees_30d') as Figure}{@const kept = fg('revenue_30d') as Figure}{@const kp = Math.max(0, Math.min(100, ((kept.value as number) / (fees.value as number)) * 100))}
                <div class="panel"><h3>What {name} earns</h3><p style="margin-top:8px"><b style="font:600 24px var(--sans);letter-spacing:-0.02em">{fees.display}</b> <span class="muted">in fees paid by users in 30 days</span></p>
                  <div class="splitbar" role="img" aria-label="{kp.toFixed(0)}% kept by the protocol"><i style="width:{kp.toFixed(1)}%"></i><u></u></div>
                  <div class="key"><span><i style="background:var(--g-l)"></i>Kept by the protocol: {kept.display}, {kp.toFixed(0)}%</span><span><i style="background:var(--o-t);border:1px solid var(--i-line)"></i>Paid on to others</span></div><p class="note">From {fees.source}.</p>
                </div>
              {/if}
            </div>
          </div>
          <details class="more"><summary>Read the detail: every figure and its source</summary><div class="in">
            <table class="tb"><thead><tr><th>Figure</th><th>Value</th><th>Source and time</th></tr></thead><tbody>{#each OV.figures.filter((f) => f.display) as f (f.key)}<tr><td>{f.label}{#if f.sub}<br /><span class="faint">{cap(f.sub)}</span>{/if}</td><td class="num">{minus(f.display)}</td><td><span class="src">{f.source}{f.at ? `, ${ddt(f.at)}` : ''}</span></td></tr>{/each}</tbody></table>
          </div></details>
        </section>
      {/if}

      {#if has.price}
        <section class="blk" id="price" aria-labelledby="h-price">
          {@render head('price', 'Price', PR.at ? `Read ${ddt(PR.at)}` : '')}
          <div class="hero2"><div>{#if storyPrice || line('price')}<p class="story">{storyPrice || line('price')}</p>{/if}</div><div class="art">{@html ART.moves(ch)}</div></div>
          <div class="panel chart">
            <div class="pricehd">{#if price != null}<span class="num">{usd(price)}</span>{/if}{#if ch[rg] != null}<span><span style="font-weight:600;color:var(--{flat(ch[rg] as number) ? 'ink' : (ch[rg] as number) >= 0 ? 'green' : 'red'})">{sign(ch[rg] as number)}</span> <span class="muted">over {PERIOD[rg] ?? rg}</span></span>{/if}
              <span class="tabs" role="group" aria-label="Period">{#each ranges as k (k)}<button class="chip" aria-pressed={k === rg} onclick={() => (range = k)}>{PERIOD[k] ?? k}</button>{/each}</span></div>
            {@html chart}
            {#if floor != null}<p class="note">{PR.floor?.line || 'The shaded band is where a condition breaks.'}</p>{/if}
            {#each PR.sources ?? [PR.source] as s (s)}{#if creditOf(s) === 'market'}<Credit kind="price" />{:else if creditOf(s) === 'onchain'}<Credit kind="onchain" />{:else if s}<p class="note">From {s}.</p>{/if}{/each}
          </div>
          {#if sym !== 'SOL' && (PR.vs_sol_pct?.['7d'] != null || PR.vs_sol_pct?.['30d'] != null)}
            <div class="panel"><h3>{sym} against SOL</h3>
              <div class="vs">{#each [['7d', '7 days'], ['30d', '30 days']].filter(([k]) => PR.vs_sol_pct[k] != null) as [k, l] (k)}{@const v = PR.vs_sol_pct[k] as number}<div><span>{l}</span><span class="trk"><i class:dn={v < 0} style="{v >= 0 ? 'left' : 'right'}:50%;width:{Math.min(50, Math.abs(v))}%"></i></span><b>{sign(v)}</b></div>{/each}</div>
              <p class="note">Right of the line is ahead of SOL.{call?.benchmark === 'SOL' ? ' The call is marked against SOL, not in dollars.' : ''}</p>
            </div>
          {/if}
        </section>
      {/if}

      {#if has.conditions}
        <section class="blk" id="conditions" aria-labelledby="h-conditions">
          {@render head('conditions', 'The call and what would prove it wrong', d.note?.written_at ? `Written ${ddt(d.note.written_at)}` : '')}
          <div class="hero2"><div>
            <p class="story">{storyCall}</p>
            {#if call && over}<p class="say">{saidPast(call.said_words).replace(/^Needed/, `${sym} needed`)}. The call stays on the Record.{stillChecked && nAll ? ' Mandate still checks each condition every day until a new call is written.' : ''}</p>
            {:else if call?.due_at}<p class="say">The call is marked right or wrong on {dd(call.due_at)} and stays on the Record either way. Until then Mandate checks each condition and tells you when one is close or broken.</p>{/if}
            {#if writingNew}<p class="say" role="status"><b>Mandate is writing a new note on {sym}.</b> {writingSlow ? 'This is taking longer than usual. The new note appears here when it is ready.' : 'It takes about a minute. The new note appears here when it is ready.'}</p>{/if}
            {#if nAll}<p style="margin-top:14px"><span class="stamp {stamp === 'holds' ? '' : stamp}">{STAMP[stamp]}{stampDate}</span></p>{/if}
          </div>{#if nAll}<div class="art">{@html ART.posts(posts)}<div class="key" style="justify-content:center">{#if posts.includes('ok')}<span class="g"><i></i>Holds, checked</span>{/if}{#if posts.includes('wait')}<span class="n"><i></i>Holds, first check to come</span>{/if}{#if posts.includes('close')}<span><i style="background:var(--o-l)"></i>Close</span>{/if}{#if posts.includes('unknown')}<span><i style="background:transparent;border:1.5px solid var(--o-r)"></i>Could not tell</span>{/if}{#if posts.includes('broken')}<span class="c"><i></i>Broken</span>{/if}</div></div>{/if}</div>
          {#if call}
            <div class="grid2">
              <div class="panel callviz"><h3>The call</h3><p style="font:500 22px/1.2 var(--serif);margin:8px 0 12px">{saidNow}</p>{#if call.band_points}{@html bandViz(call.band_points, sym, bench, call.said, call.result?.points ?? null)}{#if stage === 'marked' && call.result}<p class="note">The dot is where {sym} ended, {call.result.right ? 'inside' : 'outside'} the green {call.said === 'within' ? 'band' : 'part'}. {markedHead(call.result)}.</p>{:else if stage === 'due'}<p class="note">{dueLine(call.due_at)}</p>{:else if call.due_at}<p class="note">{call.said === 'within' ? `Right if ${sym} ends inside the green band on ${dd(call.due_at)}.` : `Right if ${sym} ends in the green part on ${dd(call.due_at)}.`}</p>{/if}{:else if over}<p class="note">{callDone}</p>{/if}</div>
              <div class="panel"><h3>How sure</h3><div style="display:grid;grid-template-columns:112px 112px;gap:28px;margin-top:10px">{@html dial(call.confidence, call.confidence + '%', '7 days', 'green')}{#if RS.view.confidence != null && days}{@html dial(RS.view.confidence, RS.view.confidence + '%', days + ' days', 'ink')}{/if}</div><p class="note">How sure Mandate {over ? 'was' : 'is'} of the call for the week{RS.view.confidence != null && days ? ', and of the longer view. The further out, the less sure' : ''}.</p></div>
            </div><Credit kind="price" />
          {/if}
          {#if daily.length}
            {#if checkedDaily}<h3 class="sub3" style="margin-top:28px">Checked every day at {String(d.check_hour ?? 11).padStart(2, '0')}:00 UTC</h3>
            {:else}<h3 class="sub3" style="margin-top:28px">{lastDaily ? `Last checked ${ddt(lastDaily)}` : 'Not checked yet'}</h3><p class="note">{WHY_DAILY}</p>{/if}
            {#each daily as c (c.id)}
              {@const g = gaugeFor(c)}{@const dst = !c.checked_at && !c.readings.length && c.status !== 'broken' && c.status !== 'close' ? 'wait' : c.status}
              <div class="cond"><div><p class="w" class:must={c.weight === 'must_hold'}>{WT[c.weight]?.[0] ?? (checkedDaily ? 'Checked every day' : 'Daily condition')}</p><p class="t">{tidy(c.text)}</p>{#if c.why}<p class="y">{tidy(c.why)}</p>{/if}</div>
                {#if g}{@render gauge(g)}{:else}<p class="judged"><Icon name={c.kind === 'news' ? 'book' : 'check'} />{c.kind === 'news' ? 'Decided from the news, not from a number.' : c.now_display ? `A yes or no: ${c.now_display.toLowerCase()}.` : c.line}</p>{/if}
                <div class="state"><b class:wait={dst !== 'holds'} style={dst === 'broken' ? 'color:var(--red)' : dst === 'close' ? 'color:var(--amber)' : ''}><Icon name={dst === 'broken' ? 'cross' : dst === 'close' ? 'warn' : dst === 'unknown' ? 'dash' : dst === 'wait' ? 'clock' : 'check'} />{dst === 'broken' ? 'Broken' : dst === 'close' ? 'Close' : dst === 'unknown' ? 'Could not check' : dst === 'wait' ? 'First check to come' : 'Holds'}</b>
                  <div class="days" aria-label="{Math.min(7, c.readings.length)} daily checks so far">{#each [0, 1, 2, 3, 4, 5, 6] as i (i)}<i class:ok={i < Math.min(7, c.readings.length)}></i>{/each}</div>
                  <span>{c.checked_at ? `Checked ${ddt(c.checked_at)}` : TH.next_check_at ? `First daily check ${dd(TH.next_check_at)}` : 'Not checked yet'}</span>{#if c.gap_display}<span>{cap(c.gap_display)}</span>{/if}</div>
              </div>
            {/each}
          {/if}
          {#if longer.length}
            <h3 class="sub3" style="margin-top:28px">{nightly ? 'On the longer view, checked every night' : lastLong ? `On the longer view, last checked ${ddt(lastLong)}` : 'On the longer view'}</h3>{#if !nightly}<p class="note">Mandate checks the longer view every night while someone has {sym} in a wallet or on a list.</p>{/if}
            {#each longer as c (c.id)}
              {@const g = gaugeFor(c)}{@const st = !c.checked_at && c.status !== 'broken' && c.status !== 'close' ? 'wait' : c.status}
              <div class="cond"><div><p class="w {WT[c.weight]?.[1] ?? ''}">{WT[c.weight]?.[0] ?? ''}</p><p class="t">{tidy(c.text)}</p>{#if c.why}<p class="y">{noStance(c.why)}</p>{/if}</div>
                {#if g}{@render gauge(g)}{:else if c.kind === 'news'}<p class="judged"><Icon name="book" />Decided from the news, not from a number.</p>{:else if st !== 'wait' && c.line}<p class="judged">{tidy(c.line)}</p>{:else}<span></span>{/if}
                <div class="state"><b class:wait={st !== 'holds'} style={st === 'broken' ? 'color:var(--red)' : st === 'close' ? 'color:var(--amber)' : st === 'unknown' ? 'color:var(--ink-2)' : ''}><Icon name={st === 'broken' ? 'cross' : st === 'close' ? 'warn' : st === 'holds' ? 'check' : st === 'unknown' ? 'dash' : 'clock'} />{st === 'broken' ? 'Broken' : st === 'close' ? 'Close' : st === 'unknown' ? 'Could not tell' : st === 'wait' ? firstCheck : 'Holds'}</b>
                  <span>{longLine(c, st)}</span></div>
              </div>
            {/each}
          {/if}
          {#if d.note && (d.note.case_for.length || d.note.case_against.length)}
            <details class="more"><summary>Read the detail: the case for and the case against</summary><div class="in">
              {#if d.note.case_for.length}<h4>The case for</h4><ul class="plain">{#each d.note.case_for as c, i (i)}<li><Icon name="check" /><span>{tidy(c.text)} {#if c.facts.length}<span class="faint">Facts {c.facts.join(', ')}</span>{/if}</span></li>{/each}</ul>{/if}
              {#if d.note.case_against.length}<h4>The case against</h4><ul class="plain">{#each d.note.case_against as c, i (i)}<li><Icon name="dash" /><span>{tidy(c.text)} {#if c.facts.length}<span class="faint">Facts {c.facts.join(', ')}</span>{/if}</span></li>{/each}</ul>{/if}
              {#if d.facts.length}<h4>The facts those numbers point to</h4><table class="tb"><tbody>{#each d.facts.filter((f) => f.used.length) as f (f.n)}<tr><td class="num">{f.n}</td><td>{f.label}</td><td class="num">{minus(f.display)}</td><td><span class="src">{f.source}{f.as_of ? `, ${ddt(f.as_of)}` : ''}</span></td></tr>{/each}</tbody></table>{/if}
            </div></details>
          {/if}
        </section>
      {/if}

      {#if !ways.length && pend('research')}
        <section class="blk" id="view" aria-labelledby="h-view" aria-busy={pend('research')?.state === 'gathering'}>
          {@render head('view', 'The longer view', '')}
          <p class="story wide" role="status">{pendLine('research')}</p>
          <p class="say">The longer view is a deep dive: what the coin may do over about 90 days, the evidence for it and what would prove it wrong. The call for the week above does not wait for it.</p>
          {@render tocome()}
          {#if neverAsked}<p class="note" style="font-size:14px">{#if !dives.open}<span class="faint">{dives.line}</span>{:else if app.signedIn}<a href="#yours">Research it now in Yours</a>{:else}<button class="lk" onclick={() => app.openSignIn()}>{DIVE.signIn}</button>{/if}</p>{/if}
        </section>
      {:else if has.view}
        <section class="blk" id="view" aria-labelledby="h-view">
          {@render head('view', 'The longer view', days ? `${days} days, against ${benchWord(RS.view.benchmark)}` : '')}
          {#if storyView.trim()}<p class="story wide">{storyView}</p>{/if}
          <div class="panel fan">
            <div>{@html fanViz(fanWays, { band, days: days ?? 90, bench: benchWord(RS.view.benchmark), from: dd(RS.written_at ?? read.built_at), to: dd(new Date(Date.parse(RS.written_at ?? read.built_at ?? new Date().toISOString()) + (days ?? 90) * 86400000).toISOString()), narrow })}</div>
            <div class="ways">{#each ways as w (w.name)}<div class={TONE[outcomeOf(w)]}><div class="hd"><span class="sw" style="height:{(2 + (w.chance ?? 0) / 7).toFixed(1)}px"></span><b>{WAY[outcomeOf(w)]}{outcomeOf(w) !== 'level' && w.move_pct ? ` by ${Math.abs(w.move_pct)}%` : ''}</b><span class="ch">{w.chance}%</span></div><p>{noStance(w.why)}</p></div>{/each}</div>
          </div>
          <p class="note">A thicker line is a likelier case. The three chances add to 100%.</p>
          <Credit kind="price" />
          {#if readerLines(RS.invalidation).length}<div class="panel" style="border-color:var(--ink)"><h3>What would change this view most</h3>{#each readerLines(RS.invalidation) as t, i (i)}<p style="font:500 19px/1.35 var(--serif);margin-top:8px;max-width:60ch">{tidy(t)}</p>{/each}</div>{/if}
          {#if noStance(RS.summary) || RS.conclusions.length}
            <details class="more"><summary>Read the detail: the summary of the research</summary><div class="in">
              {#if noStance(RS.summary)}<p>{noStance(RS.summary)}</p>{/if}
              {#if readerLines(RS.conclusions).length}<h4>What it comes to</h4><ul class="plain">{#each readerLines(RS.conclusions) as t, i (i)}<li><Icon name="right" /><span>{noStance(priced(t))}</span></li>{/each}</ul>{/if}
            </div></details>
          {/if}
        </section>
      {/if}

      {#if has.evidence}
        <section class="blk" id="evidence" aria-labelledby="h-evidence">
          {@render head('evidence', 'The evidence', RS.written_at ? 'From the deep dive' : '')}
          <div class="hero2"><div><p class="story">{storyEvidence}</p>
            <p class="say">A claim counts only when Mandate opened its source or it rests on a stored figure.{strengthWord ? ` The evidence is ${strengthWord.toLowerCase()}${empty.length ? `, and empty on ${empty.join(', ')}` : ''}.` : ''}</p></div>
            <div class="art">{@html ART.pile(srcs.length, nFor + nOut, nAg)}</div></div>
          <div class="panel"><h3>Each square is one claim</h3>
            <div class="cl" role="img" aria-label="{nFor} claims for, {nAg} against, {nOff} about risks, {nOut} not counted, {nLess} given less weight">{#each squares as c (c.id)}{@const e = effectOf(c)}<i class="{e === 'none' ? 'out' : e === 'adds' ? '' : e === 'against' ? 'no' : 'off'}{e !== 'none' && isLess(c) ? ' less' : ''}" title={tidy(c.text)}></i>{/each}</div>
            <div class="key"><span class="g"><i></i>For {sym}: {nFor}</span><span class="c"><i></i>Against: {nAg}</span>{#if nOff}<span><i class="off"></i>About a risk, takes points off: {nOff}</span>{/if}{#if nOut}<span><i style="background:none;border:1px dashed var(--ink-3)"></i>Not counted, source not opened: {nOut}</span>{/if}{#if nLess}<span><i style="background:repeating-linear-gradient(135deg,var(--green) 0 2px,var(--sheet) 2px 5px);border:1px solid var(--green)"></i>Given less weight after being argued against: {nLess}</span>{/if}</div>
            <div class="bal"><div><h4>Strongest for</h4><ul class="plain">{#each topClaims(true) as c (c.id)}{@render claimLi(c)}{/each}</ul></div>{#if topClaims(false).length}<div class="no"><h4>Strongest against</h4><ul class="plain">{#each topClaims(false) as c (c.id)}{@render claimLi(c)}{/each}</ul></div>{:else if riskClaims.length}<div class="risk"><h4>About risks</h4><ul class="plain">{#each riskClaims.slice(0, 3) as c (c.id)}{@render claimLi(c, true)}{/each}</ul></div>{:else}<div class="no"><h4>Strongest against</h4><p class="faint" style="font-size:14px;margin-top:8px">No claim counts against {sym}.</p></div>{/if}</div>
          </div>
          {#if score != null && parts.length}
            <div class="panel"><div class="strhd">{@html dial(score, String(Math.round(score)), 'of 100', score < 40 ? 'amber-line' : 'ink')}<div><h3 class="sub3">How strong the evidence is{strengthWord ? `: ${strengthWord.toLowerCase()}` : ''}</h3><p style="margin-top:6px;color:var(--ink-2);max-width:60ch">The score counts what Mandate could tie to a source, topic by topic. The length of a bar is how much the topic matters; the dark part is how much of it is backed. An empty bar is a topic where nothing was found.</p></div></div>
              <div class="str">{#each parts as x (x.key)}<div class:zero={!x.points}><span class="l">{x.label}</span><span class="trk" style="width:{((x.max / partMax) * 100).toFixed(1)}%"><i style="width:calc({((x.points / (x.max || 1)) * 100).toFixed(1)}% + {x.points ? 2 : 0}px)"></i></span><span class="v">{x.points ? `${Number(x.points.toFixed(1))} of ${x.max}` : 'Nothing found'}</span></div>{/each}{#if RS.strength.penalty}<div class="pen"><span class="l">{RS.strength.risk_claims && RS.strength.risk_claims === (nOff || CL.filter((c) => /^risk/i.test(c.topic)).length) ? `The ${RS.strength.risk_claims} ${RS.strength.risk_claims === 1 ? 'claim' : 'claims'} about risks` : 'Claims about risks'}</span><span></span><span class="v">Took {Number(RS.strength.penalty.toFixed(1))} off</span></div>{/if}</div>{#if RS.strength.evidence != null && RS.strength.penalty}<p class="note">The claims earned {Number(RS.strength.evidence.toFixed(1))} points and the claims about risks took {Number(RS.strength.penalty.toFixed(1))} off, which leaves {Math.round(score ?? 0)} of 100.</p>{/if}
            </div>
          {/if}
          {#if risks.length || questions.length}
            <div class="grid2">
              {#if risks.length}<div class="panel"><h3>Key risks</h3><ul class="plain">{#each risks as k, i (i)}<li><Icon name="warn" cls="warn" /><span><span class="sev" class:high={k.severity === 'high'}>{k.severity === 'high' ? 'High' : k.severity === 'low' ? 'Low' : 'Medium'}</span>{tidy(readerLines([k.text])[0])}</span></li>{/each}</ul></div>{/if}
              {#if questions.length}<div class="panel"><h3>What the research could not answer</h3><ul class="plain">{#each questions as t, i (i)}<li><Icon name="ask" /><span>{tidy(t)}</span></li>{/each}</ul></div>{/if}
            </div>
          {/if}
          <details class="more"><summary>Read the detail: all {CL.length} claims and their sources</summary><div class="in">
            <table class="tb"><thead><tr><th>Claim</th><th>About</th><th>Source</th></tr></thead><tbody>{#each CL as c (c.id)}<tr><td>{tidy(c.text)}{#if c.challenge?.text}<br /><span class="faint">Argued against: {tidy(c.challenge.text)}{c.challenge.settle ? ` What would settle it: ${tidy(c.challenge.settle)}` : ''}</span>{/if}</td><td>{c.topic}<br /><span class="faint">{({ adds: 'For', against: 'Against', takes_off: 'Takes points off', none: 'Not counted' } as Record<string, string>)[effectOf(c)] ?? 'Not counted'}</span></td><td class="src">{#if safeUrl(c.source?.url)}<a href={safeUrl(c.source.url)} target="_blank" rel="noopener noreferrer">{c.source.name}</a>{:else}{c.source?.name ?? ''}{/if}</td></tr>{/each}</tbody></table>
            {#if RS.dives.length}<h4>Deep dives</h4><ul class="plain">{#each RS.dives as v (v.id)}<li><Icon name="book" /><span><a href="/research/deep-dive/{encodeURIComponent(v.id)}">Deep dive</a>{v.strength != null ? ` · evidence ${Math.round(v.strength)} of 100` : ''}{#if shownDive(v)}{' · '}<span class="faint">shown above</span>{/if}</span></li>{/each}</ul>{/if}
          </div></details>
        </section>
      {/if}

      {#if !hasVal && pend('valuation') && !pend('research')}
        <section class="blk" id="valuation" aria-labelledby="h-valuation">
          {@render head('valuation', 'Valuation', '')}
          <p class="story wide" role="status">{pendLine('valuation')}</p>
        </section>
      {:else if has.valuation}
        <section class="blk" id="valuation" aria-labelledby="h-valuation">
          {@render head('valuation', 'Valuation', VAL.written_at ? 'From a deep dive' : '')}
          {#if noVal && VAL.line}<p class="story wide">{tidy(VAL.line)}</p>{:else if storyValue || line('valuation')}<p class="story wide">{storyValue || line('valuation')}</p>{/if}
          {#if hasVal}
          <div class="panel"><div class="valrow">
            <div style="display:grid;place-items:center">{@html ART.cols([['Low case', lowU as number, 's'], ['Fair value', fair as number, 'g'], ['Price', price as number, 'k'], ['High case', highU as number, 's']])}</div>
            <div><h3 class="sub3">Where the price sits</h3>
              {#if stepOn >= 0}<div class="steps5">{#each ['Well above fair value', 'Above', 'Close to fair value', 'Below', 'Well below fair value'] as l, i (l)}<div class:on={i === stepOn}><i></i>{l}</div>{/each}</div>{/if}
              <div class="rng" style="margin-top:28px"><span class="bar"></span><span class="fv" style="left:{at(fair as number)}%"></span><span class="px" style="left:{at(price as number)}%"></span></div><div class="rngl"><span>{caseLabel('bear', 'Low case')} {usd(lowU as number)}</span><span>{caseLabel('bull', 'High case')} {usd(highU as number)}</span></div>
              <div class="key"><span class="d"><i></i>Fair value {usd(fair as number)}</span><span class="o"><i></i>Price {usd(price as number)}</span></div>
              {#if gap != null}<p class="note" style="font-size:14px;color:var(--ink-2)">Fair value is {Math.abs(gap).toFixed(0)}% {gap < 0 ? 'under' : 'over'} the price.{VAL.confidence ? ` Mandate's confidence in it is ${VAL.confidence}.` : ''}</p>{/if}
            </div>
          </div></div>
          {#if VAL.basis_line}<p class="note">{tidy(VAL.basis_line)}</p>{/if}
          {/if}
          {#if vCases.length && !noVal}
            <div class="panel"><h3>What it could be worth</h3><div class="vcases">
              {#each vCases as c (c.name)}<div><span class="lab">{c.label || c.name}</span><b>{c.target_usd != null ? usd(c.target_usd) : c.display}</b>{#if c.probability != null}<span class="ch">{Math.round(c.probability <= 1 ? c.probability * 100 : c.probability)}% chance</span>{/if}{#if c.basis}<p class="note">{priced(c.basis)}</p>{/if}</div>{/each}
            </div></div>
          {/if}
          <Credit kind="price" />
          {#if (!newVal && (VAL.method.length || VAL.compared_with.length || VAL.line)) || vBases.length || vPeers.length}
            <details class="more"><summary>Read the detail: how it was valued</summary><div class="in">
              {#if VAL.line && !newVal}<p>{noStance(VAL.line)}</p>{/if}
              {#if vBases.length}<h4>Each way of measuring it</h4><ul class="plain">{#each vBases as b (b.key)}<li><Icon name={b.used ? 'check' : 'dash'} /><span>{priced(b.display)}{#if !b.used}{' '}<span class="faint">Not used for the value.</span>{/if}</span></li>{/each}</ul>{/if}
              {#if vPeers.length}<h4>Its peers{VAL.peers?.category ? `: ${VAL.peers.category}` : ''}</h4>{#if VAL.peers?.line}<p>{tidy(VAL.peers.line)}</p>{/if}
                <div class="peers"><table class="tb"><thead><tr><th>Coin</th><th>Market value</th><th>Fees, 30 days</th><th>× a year of fees</th></tr></thead><tbody>{#each vPeers as p (p.symbol + p.name)}<tr><td>{p.name} <span class="faint">{p.symbol}</span></td><td class="num">{big(p.market_cap_usd)}</td><td class="num">{big(p.fees_30d_usd)}</td><td class="num">{times(p.fees_multiple)}</td></tr>{/each}</tbody></table></div>{/if}
              {#each newVal ? [] : readerLines(VAL.method) as m, i (i)}<p>{noStance(m)}</p>{/each}
              {#if VAL.compared_with.length && !newVal}<h4>Compared with</h4><table class="tb"><tbody>{#each VAL.compared_with as c, i (i)}<tr><td>{c.name} <span class="faint">{c.symbol}</span></td><td>{c.figure}</td><td class="num">{c.display}</td><td><span class="src">{c.source?.name ?? ''}</span></td></tr>{/each}</tbody></table>{/if}
            </div></details>
          {/if}
        </section>
      {/if}

      {#if has.holders}
        <section class="blk" id="holders" aria-labelledby="h-holders">
          {@render head('holders', 'Holders and safety', read.sections.onchain?.at ? `Read ${ddt(read.sections.onchain.at)}` : '')}
          {#if storyHolders || line('onchain')}<p class="story wide">{storyHolders || line('onchain')}</p>{/if}
          {#if chk.length}<div class="grade" role="list" aria-label="Mandate's checks">{#each chk as c (c.key)}<div class={LV[c.level]?.[1] ?? ''} role="listitem"><p class="l">{c.label}</p><p class="v">{minus(c.value)}</p><p class="g"><Icon name={LV[c.level]?.[2] ?? 'dash'} />{LV[c.level]?.[0] ?? 'Not known'}</p></div>{/each}</div>{/if}
          <div class="grid2">
            {#if tower}
              <div class="panel"><h3>Who holds it</h3><div style="display:grid;place-items:center;margin-top:8px">{@html ART.tower(tower, sym)}</div>
                {#if c10}{@const g = gaugeFor(c10)}<p class="note" style="margin-bottom:14px">A daily condition watches the 10 largest{c10.gap_display ? `: ${c10.gap_display}` : ''}.</p>{#if g}{@render gauge(g)}{/if}{/if}
              </div>
            {/if}
            {#if HT.length}
              <div class="panel"><h3>The {HT.length} largest wallets</h3>
                <div class="hbars">{#each HT as w (w.rank)}<div class:big={w.share > 10} style={HT.some((x) => x.label) ? 'grid-template-columns:18px 132px minmax(0,1fr) 50px' : ''}><span>{w.rank}</span><a class:mono={!w.label} href="https://solscan.io/account/{encodeURIComponent(w.address)}" target="_blank" rel="noopener noreferrer" title={w.label ? shortAddr(w.address) : 'Not named'}>{w.label || shortAddr(w.address)}</a><span class="trk"><i style="width:{((w.share / (HT[0].share || 1)) * 100).toFixed(1)}%"></i></span><b>{w.share.toFixed(1)}%</b></div>{/each}</div>
                {#if htr.length > 2}<h3 style="margin-top:22px">Wallets that hold it, over time</h3><div style="margin-top:8px">{@html spark(htr.map((t) => t.value), 400, 46)}</div><div class="rngl"><span>{dd(htr[0].at)}: {htr[0].value.toLocaleString('en-US')}</span><span>{dd(htr[htr.length - 1].at)}: {htr[htr.length - 1].value.toLocaleString('en-US')}</span></div>{/if}
              </div>
            {/if}
          </div>
          <div class="grid2">
            <div class="panel"><h3>Safety</h3>
              <div class="safe" style="grid-template-columns:1fr">{#each [OC.contract.mint_authority, OC.contract.freeze_authority] as a, i (i)}{#if a.line}<div>{@html ART.shield(a.open === false)}<span><b>{a.line}</b><small>{i ? 'Whether holdings can be frozen' : `Whether new ${sym} can still be made`}</small></span></div>{/if}{/each}</div>
              {#if OC.origin.line}<p class="note">{OC.origin.launchpad ? `Launched on ${OC.origin.launchpad}. ` : ''}{OC.origin.line}</p>{/if}<p class="note">From Solana.</p>
            </div>
            {#if OC.pools.length}
              <div class="panel"><h3>Where it trades</h3>{#if pm}<p style="margin-top:6px"><b style="font:600 22px var(--sans)">{pm.display}</b> <span class="muted">{pm.sub}{pm.at ? `, read ${ddt(pm.at)}` : ''}</span></p>{/if}
                <div class="hbars" style="margin-top:10px">{#each OC.pools.slice(0, 5) as pl, i (pl.address)}<div style="grid-template-columns:18px 118px minmax(0,1fr) 50px"><span>{i + 1}</span><span>{pl.pair} <span class="faint">{pl.dex}</span></span><span class="trk"><i style="width:{Math.min(100, pl.share ?? 0)}%"></i></span><b>{pl.share != null ? pl.share.toFixed(1) + '%' : ''}</b></div>{/each}</div>
                {#if OC.pools_line}<p class="note">{OC.pools_line}</p>{/if}
              </div>
            {/if}
          </div>
          {#if OC.figures.some((f) => creditOf(f.source) === 'onchain')}<Credit kind="onchain" />{/if}
          <details class="more"><summary>Read the detail: each check with its limits, and what Mandate could not check</summary><div class="in">
            <table class="tb"><thead><tr><th>Check</th><th>Value</th><th>Limits</th></tr></thead><tbody>{#each OC.checks as c (c.key)}<tr><td>{c.label}<br /><span class="faint">{c.line}</span></td><td class="num">{minus(c.value)}</td><td><span class="src" style="white-space:normal">{minus(c.limit)}</span></td></tr>{/each}</tbody></table>
            {#if OC.pools.length > 5}<h4>Every pool</h4><table class="tb"><thead><tr><th>Pool</th><th>Money in it</th><th>Share</th></tr></thead><tbody>{#each OC.pools as pl (pl.address)}<tr><td>{#if safeUrl(pl.url)}<a href={safeUrl(pl.url)} target="_blank" rel="noopener noreferrer">{pl.pair}</a>{:else}{pl.pair}{/if} <span class="faint">{pl.dex}</span></td><td class="num">{pl.money_usd != null ? money(pl.money_usd) : ''}</td><td class="num">{pl.share != null ? pl.share.toFixed(1) + '%' : ''}</td></tr>{/each}</tbody></table>{/if}
            {#if gapLines.length}<h4>What Mandate could not check</h4><ul class="plain">{#each gapLines as g (g)}<li><Icon name="dash" /><span>{g}</span></li>{/each}</ul>{/if}
          </div></details>
        </section>
      {/if}

      {#if has.community}
        <section class="blk" id="community" aria-labelledby="h-community">
          {@render head('community', 'Community and news', social[0]?.at ? `Read ${ddt(social[0].at)}` : '')}
          <div class="hero2"><div>{#if storyCrowd}<p class="story">{storyCrowd}</p>{/if}{#if socialSay}<p class="say">{socialSay}</p>{/if}</div>{#if per}<div class="art">{@html ART.crowd(per)}</div>{/if}</div>
          {#if social.length}<div class="figs4 soc" style="--n:{Math.min(4, social.length)}">{#each social.slice(0, 4) as f (f.key)}<div class="fig"><p class="l">{f.label}</p><p class="v">{f.display}</p><p class="s">{f.sub ? f.sub + ' · ' : ''}From {f.source}</p></div>{/each}</div>{/if}
          {#if news.length || d.checks.news?.reason}
            <div class="panel"><h3>In the news</h3>
              {#if news.length}<ul class="newsl">{#each news as n, i (i)}<li><span class="when">{dd(n.at)}</span><span>{n.text}{#if n.source?.name}<small><span class="d">{dd(n.at)} ·&nbsp;</span>{#if safeUrl(n.source.url)}<a href={safeUrl(n.source.url)} target="_blank" rel="noopener noreferrer">{n.source.name}</a>{:else}{n.source.name}{/if}</small>{/if}</span></li>{/each}</ul>{/if}
              {#if d.checks.news?.reason}<p class="note">{d.checks.news.reason}{read.record.news_read_at ? ` Read ${ddt(read.record.news_read_at)}.` : ''}</p>{/if}
              {#if news.some((n) => n.source && !n.source.opened)}<p class="note">Headlines as their sources printed them. Mandate rests a claim only on a page it opened.</p>{/if}
            </div>
          {/if}
        </section>
      {/if}

      {#if has.timeline}
        <section class="blk" id="timeline" aria-labelledby="h-timeline">
          {@render head('timeline', 'Timeline', 'Newest first')}
          {#if storyTime}<p class="story wide">{storyTime}</p>{/if}
          <ol class="tl">
            {#if coming.length}<span class="gap">Coming next</span>{#each coming as [t, a, b] (t + a)}<li class="next"><span class="d"></span><span class="when">{ddt(t)}</span><span class="what"><b>{a}</b>{#if b}<small>{b}</small>{/if}</span></li>{/each}{/if}
            {#if past.length}<span class="gap" style="margin-top:8px">So far</span>{#each past as e, i (i)}<li><span class="d"></span><span class="when">{ddt(e.at)}</span><span class="what"><b>{e.text}</b></span></li>{/each}{/if}
          </ol>
          {#if read.record.past_calls?.length}<h3 class="sub3" style="margin-top:24px">Past calls</h3><ul class="plain">{#each read.record.past_calls as c, i (i)}<li><Icon name={c.outcome === 'right' ? 'check' : c.outcome === 'wrong' ? 'cross' : 'clock'} /><span>{c.line} <span class="faint">{dd(c.written_at)}{c.result_line ? ` · ${c.result_line}` : ''}</span></span></li>{/each}</ul>{/if}
        </section>
      {/if}

      {#if has.sources}
        <section class="blk" id="sources" aria-labelledby="h-sources">
          {@render head('sources', 'Sources and links', '')}
          <p class="story wide">Where every number and claim on this page came from.</p>
          <div class="grid2">
            {#if srcs.length}
              <div class="panel"><h3>Every source, and how much of it Mandate opened</h3>
                <div class="srcbar">{#each srcs as x (x.name + x.kind)}<div><span>{x.name}</span><span class="trk" role="img" aria-label="{x.opened} of {x.count} opened">{#each Array.from({ length: Math.min(24, x.count) }, (_, i) => i) as i (i)}<i class:no={i >= x.opened}></i>{/each}</span><span>{x.opened} of {x.count} opened</span></div>{/each}</div>
                <p class="note">A square is one page or figure. A dashed square was reported by someone else and not opened, so nothing rests on it.</p>
              </div>
            {/if}
            <div class="panel"><h3>Find {sym}</h3>
              <div class="srcs">{#each read.record.find_it.filter((l) => safeUrl(l.url)) as l (l.url)}<a class="chip" href={l.url} target="_blank" rel="noopener noreferrer">{l.label}<Icon name="out" /></a>{/each}</div>
              {#if read.record.project.some((l) => safeUrl(l.url))}<h3 style="margin-top:20px">The project's own links</h3><div class="srcs">{#each read.record.project.filter((l) => safeUrl(l.url)) as l (l.url)}<a class="chip" href={l.url} target="_blank" rel="noopener noreferrer" title="From {l.from}">{l.label}<Icon name="out" /></a>{/each}</div>{/if}
              <h3 style="margin-top:20px">Coin's address</h3><p class="mono" style="margin-top:8px;word-break:break-all">{read.coin.mint || d.mint}</p>
            </div>
          </div>
        </section>
      {/if}

      <p class="split">End of the shared research</p>
      {@render yours?.()}
    </div>
  </div>
</div>
