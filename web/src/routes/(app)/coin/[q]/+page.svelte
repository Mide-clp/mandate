<!-- A coin: one research note with its evidence beside it.
     The call, the case for, the case against and the conditions go down a reading column.
     Each numbered fact with its source is beside them on desk, and after them on a phone.
     On a phone, a fact or a condition opens as a bottom sheet. ?k= opens a condition, ?fact= a fact.
     With no note, the states writing, limit, thin, none and stopped show only the facts.
     stopped: the last try ended with no note. The states dead, not_found and not_solana say why. -->
<script lang="ts">
  import { looksLikeAddress } from '$lib/checkup';
  import { tick } from 'svelte';
  import { page } from '$app/state';
  import { ApiError, api, send, dayUsed } from '$lib/api';
  import { app } from '$lib/state/app.svelte';
  import { view } from '$lib/state/view.svelte';
  import { short, usd, pct } from '$lib/format';
  import { getHoldings } from '$lib/holdings';
  import { callStage, dueLine, getDesk, GROUPS, GROUP_NAME, dd, ddt, ddy, how, type Desk, type Condition, type Fact, type Group } from '$lib/desk';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Cell from '$lib/kit/Cell.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  import Lookup from '$lib/kit/Lookup.svelte';
  import Sheet from '$lib/kit/Sheet.svelte';
  import SourceSaid from '$lib/kit/SourceSaid.svelte';
  import type { St } from '$lib/kit/icons';
  import { getCoinResearch, type CoinResearch } from '$lib/research/api';
  import { getCoinRead, type CoinRead } from '$lib/research/read';
  import Overview from '$lib/research/Overview.svelte';
  import Chain from '$lib/research/Chain.svelte';
  import Sources from '$lib/research/Sources.svelte';
  import { predState, predWeight, rowState, DIVE_MARK, bylineWords } from '$lib/research/words';
  import Price from '$lib/research/Price.svelte';
  import Cases from '$lib/research/Cases.svelte';
  import Behind from '$lib/research/Behind.svelte';
  import Valuation from '$lib/research/Valuation.svelte';
  import OnChain from '$lib/research/OnChain.svelte';
  import Credit from '$lib/research/Credit.svelte';
  import { readerLines, noStance, tidy } from '$lib/research/words';
  import Yours from '$lib/research/Yours.svelte';
  import { diveAgainWords, wantsDive } from '$lib/research/dives.svelte';
  import { rememberOpened } from '$lib/research/opened';
  import { limitOf, type Limit } from '$lib/limits';
  import LimitCard from '$lib/kit/LimitCard.svelte';
  import Infographic from '$lib/research/Infographic.svelte';

  const q = $derived((page.params.q ?? '').trim());
  let d = $state<Desk | null>(null);
  let err = $state('');
  // The visitor used all coin reads for the day. The page says so, with the time they come back.
  let spent = $state(false);
  // The day's limit for a refused new coin: which limit, how many, the reset time, and the coin's name.
  let lim = $state<Limit>({});
  let limCoin = $state<{ mint?: string; symbol?: string | null; name?: string | null; image?: string | null } | null>(null);
  let only = $state(false); // show only the facts the note uses
  let openN = $state<number | null>(null); // the fact opened in place (desk)
  let cond = $state<number | null>(null); // the condition shown in the column (desk)
  let sheet = $state<{ kind: 'fact' | 'cond'; n: number } | null>(null);
  let hot = $state<number | null>(null);
  let stored = $state<string | null>(null);
  let held = $state<{ value: number | null; share: number | null } | null>(null);
  let rail = $state<HTMLElement>();
  // A head price older than five minutes shows the time of its read.
  const old = (iso: string | null | undefined) => !!iso && Date.now() - new Date(iso).getTime() > 5 * 60_000;
  // The shared research on this coin, the same for everyone. The page reads it when the coin is known. A read starts no work.
  let r = $state<CoinResearch | null>(null);
  const subjectId = $derived(d?.research?.subject_id ?? null);
  $effect(() => {
    const id = subjectId;
    void rtry; // Try again reads it once more
    r = null;
    rfail = false;
    rslow = false;
    if (!id) return;
    const t = setTimeout(() => (rslow = true), 3000);
    getCoinResearch(id).then((x) => id === subjectId && (r = x), () => id === subjectId && (rfail = true)).finally(() => clearTimeout(t));
    return () => clearTimeout(t);
  });
  let rfail = $state(false);
  // The same research in one read, with the overview, the full on-chain part and the sources.
  // If Mandate cannot give it for a coin, the coin keeps its current page.
  let read = $state<CoinRead | null>(null);
  const readKey = $derived(d?.mint || d?.id || null);
  $effect(() => {
    const k = readKey;
    void rtry;
    read = null;
    readFail = false;
    if (!k) return;
    getCoinRead(k).then((x) => k === readKey && ((read = x), rememberOpened(x.coin)), () => k === readKey && (readFail = true));
  });
  let rtry = $state(0);
  let readFail = $state(false);
  // A coin with a note waits for its read under the same frame. Thus the note layout never shows for a moment first.
  // the facts arrived after the coin's answer was made: the research read has them, so the page is not thin
  const factsNow = $derived(d?.state === 'thin' && !!read && read.sections?.overview?.state === 'ready');
  const waitRead = $derived(!!d && !['writing', 'limit', 'thin', 'none', 'stopped', 'dead', 'not_found', 'not_solana'].includes(d.state) && !read && !readFail);
  const preds = $derived(r?.thesis?.current?.predicates ?? []);
  const researchAt = $derived((d as { research_at?: string } | null)?.research_at ?? r?.report?.report.created_at ?? d?.note?.written_at ?? null);
  const nextAt = $derived((d as { next_update_at?: string } | null)?.next_update_at ?? null);
  // The week's chances show only when they are about the week. Cases for a longer period go to Bull, base and bear.
  const weekWays = $derived((d?.ways ?? []).some((w) => /\b(?!7 days)\d+ days\b|\bmonths?\b/.test(w.text)) ? [] : (d?.ways ?? []));
  const JUMP = $derived(
    ([['#overview', 'Overview', !!read?.overview.figures.length], ['#price', 'Price', !!r?.market], ['#case', 'The case', !!d?.note], ['#cases', 'Bull, base and bear', !!r?.report?.call?.scenarios?.length], ['#conditions', 'What would prove it wrong', !!d?.conditions.length], ['#yours', 'Yours', true], ['#research', 'The research', !!subjectId], ['#valuation', 'Valuation', r?.report?.report.value_gap_pct != null], ['#onchain', 'On-chain', !!d?.mint], ['#sources', 'Sources', !!read], ['#earlier', 'History', !!d?.versions.length]] as [string, string, boolean][]).filter((j) => j[2])
  );
  const desk = () => matchMedia('(min-width: 861px)').matches;

  let timer: ReturnType<typeof setTimeout> | undefined;
  function load(want: string, first: boolean) {
    getDesk(want).then(
      (r) => {
        if (want !== q) return;
        const before = d?.note?.id;
        d = r;
        err = '';
        // A new note took the place of the one on the page: its research is read again.
        if (!first && before != null && r.note && r.note.id !== before) rtry++;
        if (first) {
          only = !desk() && r.state === 'ready';
          // A coin from the field or from a wallet starts its note at once.
          if (r.state === 'none' && page.url.searchParams.get('w') === '1') start(!anyway);
          const k = Number(page.url.searchParams.get('k')), f = Number(page.url.searchParams.get('fact'));
          if (k) tick().then(() => openCond(k));
          else if (f) tick().then(() => openFact(f));
        }
        // A note in progress shows when it is ready, without a reload.
        // So does a new note on a coin whose call has ended.
        if (r.state === 'writing' || (r.state === 'ready' && r.writing_since)) timer = setTimeout(() => load(want, false), 6000);
      },
      (e) => {
        if (want !== q) return;
        spent = dayUsed(e);
        lim = spent ? limitOf(e) : {};
        limCoin = spent && e instanceof ApiError ? ((e.body.coin as typeof limCoin) ?? null) : null;
        err = e instanceof ApiError && e.sentence ? e.sentence : 'Try again in a minute.';
      }
    );
  }
  let slow3 = $state(false);
  let rslow = $state(false);
  function again() {
    err = '';
    spent = false;
    load(q, true);
  }
  $effect(() => {
    const want = q;
    d = null;
    err = '';
    cond = null;
    openN = null;
    sheet = null;
    held = null;
    slow3 = false;
    // A read that takes more than three seconds says what it does.
    const t3 = setTimeout(() => (slow3 = true), 3000);
    load(want, true);
    return () => (clearTimeout(timer), clearTimeout(t3));
  });
  // When the wallet in view holds the coin, the head gives the coin's share of the wallet.
  $effect(() => {
    const a = view.address, mint = d?.mint;
    held = null; // another wallet picked in the switcher answers for itself
    if (!a || !mint) return;
    getHoldings(a, null).then(
      (h) => {
        const row = [...h.judged, ...h.listed].find((x) => x.mint === mint);
        if (row && d?.mint === mint && view.address === a) held = { value: row.value_usd, share: row.share };
      },
      () => {}
    );
  });

  // an address is shortened, a ticker is capitalised, anything else (a name such as jupiter-exchange-solana) prints whole as typed
  const sym = $derived(d?.symbol || read?.coin?.symbol ||
    (d?.mint ? short(d.mint) : looksLikeAddress(q) ? short(q) : /^\$?[A-Za-z0-9]{1,10}$/.test(q) ? q.toUpperCase().replace(/^\$/, '') : q));
  const note = $derived(d?.note ?? null);
  const call = $derived(note?.call ?? null);
  const bench = $derived(call?.benchmark === 'BTC' ? 'Bitcoin' : call?.benchmark || 'SOL');
  const band = $derived(call?.band_points || 5);
  const noNote = $derived(!!d && ['writing', 'limit', 'thin', 'none', 'stopped'].includes(d.state));
  // A note still in progress after five minutes: the page says so. During writing, the page reads it every few seconds.
  const slow = (x: Desk) => x.state === 'writing' && !!x.writing_since && Date.now() - Date.parse(x.writing_since) > 5 * 60_000;
  /* The call's week: open, ended with no result yet (due), or marked. After the week the page speaks of the call in the past. */
  const stage = $derived(callStage(call));
  const weekOver = $derived(stage !== 'open');
  const will = $derived(weekOver ? 'Mandate said that ' : ''), end = $derived(weekOver ? 'would end' : 'will end');
  const says = $derived(!call ? `Mandate's note on ${sym}.` : call.said === 'within' ? `${will}${sym} ${end} the week within ${band}% of ${bench}'s move, up or down.` : `${will}${sym} ${end} the week more than ${band}% ${call.said === 'behind' ? 'behind' : 'ahead of'} ${bench}'s move.`);
  const rule = $derived(!call ? '' : call.said === 'within' ? `Within ${band}% of ${bench}'s move, up or down` : `More than ${band}% ${call.said === 'behind' ? 'behind' : 'ahead of'} ${bench}'s move`);
  const hour = $derived(String(d?.check_hour ?? 11).padStart(2, '0') + ':00');
  const written = $derived(note?.written_at ? new Date(note.written_at) : null);
  const firstCheck = $derived(written ? new Date(written.getTime() + 86400000).toISOString() : null);
  const day = $derived(d?.so_far?.day ?? (written ? Math.min(7, Math.floor((Date.now() - written.getTime()) / 86400000)) : 0));
  // The gap between the two 7-day changes, in percentage points, written as %: "6.2% ahead of SOL". One name a benchmark: SOL, Bitcoin.
  const vs = (v: number, b: string) => { const n = b === 'BTC' ? 'Bitcoin' : b; return Math.abs(v) < 0.05 ? `level with ${n}` : `${Math.abs(v).toFixed(1)}% ${v > 0 ? 'ahead of' : 'behind'} ${n}`; };
  const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
  const pos = (v: number) => Math.max(2, Math.min(98, 50 + v * (50 / 15)));
  const usedFacts = $derived(d?.facts.filter((f) => f.used.length) ?? []);
  const offCond = $derived(call && !call.stands ? (d?.conditions.find((c) => c.state === 'broken' && c.severity === 'fatal') ?? d?.conditions.find((c) => c.state === 'broken') ?? null) : null);
  const LV: Record<string, [St, string]> = { ok: ['holds', 'OK'], watch: ['out', 'Worth watching'], risk: ['broken', 'At risk'], unknown: ['unknown', 'Could not check'] };
  const CHECKS: Group[] = ['social', 'news', 'holders', 'liquidity', 'safety'];
  const factAt = (f: Fact) => ddt(f.as_of).replace(' UTC', '');
  const fact = (n: number) => d?.facts.find((f) => f.n === n) ?? null;
  const usedWords = (f: Fact) =>
    f.used.map((u) => {
      if (u === 'for') return 'A claim in the case for';
      if (u === 'against') return 'A claim in the case against';
      const k = d?.conditions.find((c) => `cond:${c.n}` === u);
      return k ? `The condition "${k.text}"` : '';
    }).filter(Boolean);
  const stWord = (k: Condition) => (k.state === 'out' ? `Outside its limit, ${k.streak} of ${k.persistence} checks in a row` : undefined);
  const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);

  function openFact(n: number) {
    if (!fact(n)) return;
    if (!desk()) return void (sheet = { kind: 'fact', n });
    cond = null;
    if (only && !fact(n)!.used.length) only = false;
    openN = n;
    tick().then(() => {
      const el = document.getElementById('f' + n);
      if (el && rail) rail.scrollTop = el.offsetTop - 130;
    });
  }
  function toggleFact(n: number) {
    if (!desk()) return void (sheet = { kind: 'fact', n });
    openN = openN === n ? null : n;
  }
  function openCond(n: number) {
    if (!d?.conditions.some((c) => c.n === n)) return;
    if (!desk()) return void (sheet = { kind: 'cond', n });
    cond = n;
    if (rail) rail.scrollTop = 0;
  }

  // A coin left out for its market gets research only when a signed-in wallet asks for it by name.
  const anyway = $derived(page.url.searchParams.get('anyway') === '1' && app.signedIn);
  let startBusy = $state(false);
  let startErr = $state('');
  async function start(quiet = false) {
    if (!d || startBusy) return;
    startBusy = true;
    startErr = '';
    try {
      await api(`/api/coin/${encodeURIComponent(d.id || q)}/note${anyway ? '?anyway=1' : ''}`, send('POST'));
      clearTimeout(timer);
      load(q, false);
    } catch (e) {
      // Only a signed-in wallet can request research.
      if (!quiet && e instanceof ApiError && e.status === 401) app.openSignIn();
      else if (!quiet) startErr = e instanceof ApiError && e.status !== 404 && e.status !== 405 && e.sentence ? e.sentence : 'Mandate could not start the note just now. The facts are ready now. Try again in a minute.';
    }
    startBusy = false;
  }

  // A condition's number at the note and at each check, against its limit.
  function chart(k: Condition) {
    if (k.kind === 'event' || k.limit == null) return null;
    const lim = k.limit;
    const pts: { v: number | null; state: string; at: string | null }[] = [{ v: k.value_at_freeze, state: 'w', at: note?.written_at ?? null }, ...k.checks.map((c) => ({ v: c.value, state: c.state as string, at: c.at }))];
    const seen = pts.filter((p) => p.v != null) as { v: number; state: string }[];
    if (!seen.length) return null;
    const vals = seen.map((p) => p.v).concat([lim]);
    const W = 380, H = 130, L = 6, R = 6, T = 16, B = 22, mn = Math.min(...vals), mx = Math.max(...vals), pad = (mx - mn) * 0.2 || 1;
    const y = (v: number) => T + (1 - (v - (mn - pad)) / (mx - mn + 2 * pad)) * (H - T - B);
    const x = (i: number) => L + (pts.length === 1 ? 0 : (i * (W - L - R)) / (pts.length - 1));
    let path = '', pen = false;
    pts.forEach((p, i) => {
      if (p.v == null) return void (pen = false);
      path += `${pen ? 'L' : 'M'}${x(i).toFixed(1)} ${y(p.v).toFixed(1)}`;
      pen = true;
    });
    const lend = seen.length > 1 && Math.abs(y(seen[0].v) - y(lim)) > Math.abs(y(seen[seen.length - 1].v) - y(lim));
    const above = seen.filter((p) => p.v > lim).length > seen.length / 2; // the word sits on the emptier side of the line
    return { W, H, L, R, T, B, path, ly: y(lim), lend, above, pts: pts.map((p, i) => ({ ...p, x: x(i), y: p.v == null ? 0 : y(p.v) })), last: pts.length > 1 ? pts[pts.length - 1].at : null };
  }
  const COL: Record<string, string> = { holds: 'var(--ink)', w: 'var(--ink-3)', out: 'var(--amber)', broken: 'var(--red-solid)', unknown: 'var(--ink-3)' };
  function spark(f: Fact) {
    const t = f.trend.map((p) => p.value);
    if (t.length < 2) return null;
    const mn = Math.min(...t), mx = Math.max(...t), w = 220, hh = 36;
    const pts = t.map((v, i) => [4 + (i * (w - 8)) / (t.length - 1), hh - 5 - (mx === mn ? 0.5 : (v - mn) / (mx - mn)) * (hh - 10)]);
    return { w, hh, n: t.length, line: pts.map((p) => p[0].toFixed(1) + ',' + p[1].toFixed(1)).join(' '), end: pts[pts.length - 1] };
  }
  function deadSub(x: Desk): string {
    const r = x.rules;
    if (x.rule === 'delisted' || !r) return `CoinGecko no longer lists ${sym}. Mandate researches a coin only while every number in a note can be checked again the next day.`;
    const t = x.trades_24h ?? 0;
    return `${sym} had ${t === 0 ? 'no trade' : t === 1 ? '1 trade' : t.toLocaleString('en-US') + ' trades'} in the last 24 hours and has ${usd(x.pool_usd ?? 0)} in its pools. Mandate researches a coin with at least ${r.min_trades_24h} trades in 24 hours and at least ${usd(r.min_pool_usd)} in its pools. That way every number in a note can be checked again the next day.`;
  }
</script>

<svelte:head><title>{sym} · Mandate</title></svelte:head>

{#snippet cite(n: number)}<button class="cite" class:hot={hot === n} aria-label="Fact {n}" onclick={() => openFact(n)} onmouseenter={() => (hot = n)} onmouseleave={() => (hot = null)}>{n}</button>{/snippet}

{#snippet factMore(f: Fact)}
  {@const sp = spark(f)}
  {#if sp}
    <svg class="spark" width={sp.w} height={sp.hh} role="img" aria-label="{sp.n} daily numbers"><polyline points={sp.line} fill="none" stroke="var(--ink)" stroke-width="1.5" /><circle cx={sp.end[0]} cy={sp.end[1]} r="2.5" fill="var(--ink)" /></svg>
    <div class="faint sparknote">One number a day since Mandate began reading it</div>
  {/if}
  <dl class="kv"><dt>From</dt><dd>{f.source}</dd><dt>Read</dt><dd>{ddt(f.as_of)}</dd></dl>
  {#if f.response_hash && d?.facts_base}<p class="said"><button class="linkb" onclick={() => (stored = f.response_hash ?? null)}>See what the source said</button></p>{/if}
  {#if f.used.length}<ul class="usedin">{#each usedWords(f) as u (u)}<li>{u}</li>{/each}</ul>
  {:else if !noNote}<p class="faint unused">No claim or condition in the note rests on this fact.</p>{/if}
{/snippet}

{#snippet factRow(f: Fact)}
  <div class="fact" class:used={f.used.length > 0} class:hot={hot === f.n} class:open={openN === f.n} id="f{f.n}">
    <button aria-expanded={openN === f.n} onclick={() => toggleFact(f.n)}>
      <span class="n">{f.n}</span><span class="lb">{f.label}<small>{f.source} · {factAt(f)}{f.sub ? ' · ' + f.sub : ''}</small></span><span class="val">{f.display}</span>
    </button>
    {#if openN === f.n}<div class="more">{@render factMore(f)}</div>{/if}
  </div>
{/snippet}

{#snippet facts(x: Desk)}
  <header>
    <div class="t"><h2 class="h2">The facts</h2><span class="faint cnt">{x.facts.length} {x.facts.length === 1 ? 'fact' : 'facts'}</span></div>
    <p class="s">{x.facts_at ? `Gathered ${ddy(x.facts_at)}, ${ddt(x.facts_at).split(', ')[1]}. ` : ''}{noNote ? 'A note is written from these and nothing else.' : 'The note was written from these and nothing else.'}</p>
    {#if !noNote}
      <div class="fl" role="group" aria-label="Which facts">
        <button class="chip" aria-pressed={!only} onclick={() => (only = false)}>All {x.facts.length}</button>
        <button class="chip" aria-pressed={only} onclick={() => (only = true)}>Used in the note {usedFacts.length}</button>
      </div>
    {/if}
  </header>
  <div class="body">
    <ul class="chk" aria-label="The five checks">
      {#each CHECKS as g (g)}
        {@const lv = x.checks[g] ?? { level: 'unknown', reason: '' }}
        <li><b>{GROUP_NAME[g]}</b><span><Mark st={LV[lv.level][0]} word={LV[lv.level][1]} /><small>{lv.reason || (lv.level === 'unknown' ? 'Mandate has no numbers for this yet.' : 'Nothing out of line.')}</small></span></li>
      {/each}
    </ul>
    {#each GROUPS as [g, name] (g)}
      {@const fs = x.facts.filter((f) => f.group === g && (!only || f.used.length))}
      {@const news = g === 'news' && !only ? x.news : []}
      {#if fs.length || news.length || !only}
        <div class="grp"><span>{name}</span><span>{fs.length + news.length || ''}</span></div>
        {#each fs as f (f.n)}{@render factRow(f)}{/each}
        {#each news as a (a.url)}
          <div class="fact news"><a href={a.url} target="_blank" rel="noopener noreferrer"><span class="lb">{a.title}<small>{[a.publisher, a.published ? dd(a.published) : ''].filter(Boolean).join(' · ')}</small></span><Icon name="out" /></a></div>
        {/each}
        {#if !fs.length && !news.length}<p class="nonum">No numbers yet</p>{/if}
        {#if g === 'social' && x.x_search && !only}<p class="xline"><b>What a search of X says.</b> {x.x_search} This is a search, not a count, and no claim in the note may rest on it.</p>{/if}
      {/if}
    {/each}
    {#if x.facts.some((f) => /coingecko/i.test(f.source))}<Credit kind="market" />{/if}
    {#if x.facts.some((f) => /geckoterminal/i.test(f.source))}<Credit kind="onchain" />{/if}
    {#if !only && x.missing.length}
      <div class="grp"><span>What Mandate could not check</span><span>{x.missing.length}</span></div>
      <ul class="gaps">{#each x.missing as m (m.label)}<li>{m.label}<small>{m.reason}</small></li>{/each}</ul>
      <p class="note">A missing fact is never guessed, and the note may not use it.</p>
    {/if}
  </div>
{/snippet}

{#snippet condDetail(k: Condition, x: Desk)}
  {@const ch = chart(k)}
  <div class="kd">
    <p class="eyebrow">Condition {k.n} of {x.conditions.length}{k.weight ? ' · ' + k.weight : ''}</p>
    <h3>{k.text}</h3>
    <p><Mark st={k.state} word={stWord(k)} />{#if k.state === 'broken' && k.broken_at}{' '}<span class="faint">on {dd(k.broken_at)}</span>{/if}</p>
    {#if ch}
      <div class="chart">
        <svg width="100%" viewBox="0 0 {ch.W} {ch.H}" role="img" aria-label="{k.text}: its number at each check against the limit">
          <line x1={ch.L} x2={ch.W - ch.R} y1={ch.ly} y2={ch.ly} stroke="var(--ink)" stroke-width="1" stroke-dasharray="4 3" />
          <text x={ch.lend ? ch.L : ch.W - ch.R} y={ch.ly + (ch.above ? 14 : -5)} text-anchor={ch.lend ? 'start' : 'end'} font-size="11" fill="var(--ink-2)">Limit</text>
          <path d={ch.path} fill="none" stroke="var(--ink-2)" stroke-width="1.5" />
          {#each ch.pts as p, i (i)}
            {#if p.v == null}<rect x={p.x - 5} y={ch.T} width="10" height={ch.H - ch.T - ch.B} fill="var(--grey-wash)" />
            {:else}<circle cx={p.x} cy={p.y} r="3.5" fill={COL[p.state] ?? 'var(--ink)'} />{/if}
          {/each}
          <text x={ch.L} y={ch.H - 5} font-size="11" fill="var(--ink-3)">{dd(note?.written_at)}, written</text>
          {#if ch.last}<text x={ch.W - ch.R} y={ch.H - 5} text-anchor="end" font-size="11" fill="var(--ink-3)">{dd(ch.last)}</text>{/if}
        </svg>
      </div>
    {/if}
    <table><tbody>
      <tr><td>When the note was written</td><td><b>{k.at_freeze || 'Not known'}</b></td></tr>
      <tr><td>At the last check</td><td><b>{k.checks.length ? k.now : 'No check yet'}</b></td></tr>
      <tr><td>Limit</td><td><b>{k.limit_text}</b></td></tr>
      {#if k.changed_at}<tr><td>Last changed</td><td><b>{dd(k.changed_at)}</b></td></tr>{/if}
    </tbody></table>
    <h4>How it is checked</h4>
    <p>{#if k.kind === 'event'}Mandate reads the news on this each day and needs 2 sources that agree{k.sources.length ? ` (${k.sources.join(', ')})` : ''}. If it finds none, it says Could not check.{:else}{d?.checked_daily === false ? 'Mandate read this number once a day while the call ran or someone had the coin.' : `Mandate reads this number once a day, from ${hour} UTC.`} It is broken after {k.persistence} {k.persistence === 1 ? 'check' : 'checks in a row'} outside its limit.{k.persistence > 1 ? ' One check outside the limit is not a break.' : ''}{/if}</p>
    {#if k.weight || k.breach_means}<h4>If it breaks</h4><p>{#if k.weight}<b>{k.weight}.</b>{' '}{/if}{k.breach_means}</p>{/if}
    <h4>Every check</h4>
    <table><tbody>
      {#each k.checks.slice().reverse() as c (c.at)}
        <tr><td>{ddt(c.at).replace(' UTC', '')}</td><td>{#if c.display}{c.display}{:else}<span class="faint">{c.reason}</span>{/if}</td><td><Mark st={c.state} word={c.state === 'out' ? `Outside, ${c.streak} of ${k.persistence}` : undefined} /></td></tr>
      {:else}
        <tr><td>The first check is on {dd(firstCheck)}, from {hour} UTC.</td></tr>
      {/each}
    </tbody></table>
    {#if k.fact}{@const fn = k.fact}<p class="tofact"><button class="btn sm" onclick={() => ((sheet = null), openFact(fn))}>See the fact it rests on ({fn})</button></p>{/if}
  </div>
{/snippet}

{#snippet idline(x: Desk, acts: boolean)}
  <div class="id">
    <span class="sym">{sym}</span>{#if x.name || read?.coin?.name}<span class="muted">{x.name || read?.coin?.name}</span>{/if}<span class="mono faint">{short(x.mint)}</span>{#if x.price}<span><b>{x.price.display}</b>{#if old(x.price.as_of)}<span class="faint asof">{' · '}{ddt(x.price.as_of)}</span>{/if}</span>{/if}
    {#if held && held.value != null}<a class="muted held" href="#yours">{view.mine ? 'You hold' : 'This wallet holds'} {usd(held.value)}{held.share != null ? `, ${pct(held.share)} of it` : ''}</a>{/if}
    {#if acts}<span class="acts"><a class="btn sm" href="#yours">Yours</a></span>{/if}
  </div>
{/snippet}

{#snippet longer()}
  {#if preds.length}
    <section class="sec" id="longer">
      <header><h2 class="h2">For the longer view</h2><span class="by">{r?.thesis?.current?.last_checked_at ? `Last checked ${ddt(r.thesis.current.last_checked_at)}` : r?.thesis?.next_check_at ? `First check ${ddt(r.thesis.next_check_at)}` : ''}</span></header>
      {#if noStance(r?.thesis?.current?.headline)}<p class="lede divesay">{noStance(r?.thesis?.current?.headline)}</p>{/if}
      <ul class="rows lv">
        {#each preds as p (p.predicate_id)}
          {@const st = predState(p)}
          <li class:broken={st[0] === 'broken'}><span><span class="c">{tidy(p.claim)}</span><span class="m">{#if predWeight(p)}<b>{predWeight(p)}</b>{/if}{p.reading?.words?.rule ? ` · ${p.reading.words.rule}` : ''}{p.breach_means ? ` · If it breaks: ${tidy(p.breach_means)}` : ''}</span></span><span class="st"><Mark st={st[0]} word={st[1]} /><small>{p.reading?.words?.latest || p.last_value || ''}</small></span></li>
        {/each}
      </ul>
    </section>
  {/if}
{/snippet}

{#snippet rwait()}
  <section class="sec" aria-busy={!rfail}>
    <header><h2 class="h2">Price and research</h2></header>
    {#if rfail}
      <p class="none">Mandate could not load the price and the research on {sym} just now. <button class="btn sm" onclick={() => rtry++}>Try again</button></p>
    {:else}
      <p class="none" role="status">{rslow ? `Reading the research on ${sym}…` : 'Loading…'}</p>
      <div aria-hidden="true">{#each [0, 1, 2] as j (j)}<div class="sk row"></div>{/each}</div>
    {/if}
  </section>
{/snippet}

{#snippet over()}
  {#if read && (read.overview.profile.text || read.overview.figures.length)}<Overview overview={read.overview} part={read.sections?.overview ?? null} {sym} />{/if}
{/snippet}

{#snippet chain()}
  {#if read}
    <Chain onchain={read.onchain} part={read.sections?.onchain ?? null} {sym} />
    <Sources record={read.record} part={read.sections?.record ?? null} {sym} />
  {/if}
{/snippet}

{#snippet shared(x: CoinResearch, k: Desk)}
  <Behind r={x} {sym} />
  <Valuation rep={x.report} />
  {#if k.mint && !read}<OnChain mint={k.mint} identity={x.identity} market={x.market} finding={x.finding} />{/if}
  {#if x.dives.length}
    <section class="sec" id="dives">
      <header><h2 class="h2">Deep dives on {sym}</h2></header>
      <div class="rows dvs">{#each x.dives as v (v.id)}{@const m = DIVE_MARK[rowState(v)]}<a href="/research/deep-dive/{encodeURIComponent(v.id)}"><b>{ddy(v.started_at)}</b><span><Mark st={m[0]} word={m[1]} /></span><Icon name="right" /></a>{/each}</div>
    </section>
  {/if}
{/snippet}

{#snippet crumb()}
  {#if held && view.address}
    <nav class="crumb" aria-label="Breadcrumb"><a href={view.home}><span class="back" aria-hidden="true">←&nbsp;</span>{view.mine ? 'Your wallet' : view.label(view.address) || 'Wallet'} <span class="mono">{short(view.address)}</span></a><span class="sep" aria-hidden="true">&nbsp;›&nbsp;</span><span class="here" aria-current="page">{sym}</span></nav>
  {/if}
{/snippet}

{#if err && spent}
  <LimitCard limit={lim} coin={limCoin} {q} onAdded={again} />
  <Foot />
{:else if err}
  <p class="eyebrow">{sym}</p><h1 class="h1 solo">Mandate could not open this coin just now.</h1><p class="lede">{err}</p><p class="back"><button class="btn go" onclick={again}>Try again</button></p><Foot />
{:else if !d || waitRead}
  <!-- The page's frame shows at once. Each part fills in after its read. -->
  <header class="mast" aria-busy="true">
    <div class="id"><span class="sym">{sym}</span></div>
    <div class="sk h" aria-hidden="true"></div><div class="sk h short" aria-hidden="true"></div>
    <p class="lede" role="status">{slow3 ? `Gathering facts on ${sym}…` : `Opening ${sym}…`}</p>
  </header>
  <div class="cols" aria-hidden="true">
    <div class="note-col">{#each [0, 1, 2] as i (i)}<div class="sec"><div class="sk line t"></div>{#each [0, 1, 2] as j (j)}<div class="sk row"></div>{/each}</div>{/each}</div>
    <div class="rail skr"><div class="sk line t"></div>{#each [0, 1, 2, 3, 4, 5, 6] as j (j)}<div class="sk row"></div>{/each}</div>
  </div>
{:else if d.state === 'dead'}
  <p class="eyebrow">{sym}</p>
  <h1 class="h1 solo">{d.line ?? `Mandate does not research ${sym}.`}</h1>
  <p class="lede">{deadSub(d)}</p>
  <ul class="rows deadrows">
    {#if d.rule !== 'delisted'}
      <li><span>Trades in the last 24 hours</span><b>{(d.trades_24h ?? 0).toLocaleString('en-US')}</b></li>
      <li><span>Money in its pools</span><b>{usd(d.pool_usd ?? 0)}</b></li>
    {/if}
    <li><span>Listed on CoinGecko</span><b>{d.rule === 'delisted' ? 'No' : 'Yes'}</b></li>
  </ul>
  <p class="note">{d.rule === 'delisted' ? `If ${sym} is listed again` : 'If trading returns'}, entering {sym} again starts its research.</p>
  <div class="again"><Lookup big /></div>
  <Foot />
{:else if d.state === 'not_found' || d.state === 'not_solana'}
  <p class="eyebrow">{sym}</p>
  {#if d.state === 'not_found'}
    <h1 class="h1 solo">Mandate cannot find a Solana coin called {sym}.</h1>
    <p class="lede">Check the spelling, or paste the coin's address. Your wallet shows the address beside the coin. Mandate needs two sources to agree on which coin a name means, so a name that only looks similar is never used.</p>
  {:else}
    <h1 class="h1 solo">{sym} is not a coin on Solana.</h1>
    <p class="lede">Mandate only researches coins on Solana. Paste a Solana coin's address, or enter another name.</p>
  {/if}
  <div class="again"><Lookup big /></div>
  <Foot />
{:else if !noNote && read}
  {@render crumb()}
  <Infographic {read} {d}>{#snippet yours()}<Yours {sym} mint={d?.mint ?? ''} {subjectId} suggested={read?.questions.suggested ?? []} perDay={read?.questions.per_day ?? null} closed={read && !read.questions.open ? (read.sections.questions?.line ?? '') : ''} canDive={!!read && wantsDive(read.sections.research)} diveAgain={read ? diveAgainWords(read.sections.research) : ''} band />{/snippet}</Infographic>
  <Foot extra={d.record_since ? `Mandate's record on ${sym} starts on ${ddy(d.record_since)}` : ''} />
{:else}
  {@render crumb()}
  {#if noNote}
    <header class="mast">
      {@render idline(d, false)}
      <h1 class="h1 wide">{d.state === 'writing' ? `Mandate is writing its note on ${sym}.` : d.state === 'stopped' ? `Mandate could not finish its note on ${sym}.` : d.state === 'thin' && !factsNow ? `Mandate found too few facts on ${sym} to write a note.` : `Mandate has the facts on ${sym}, and no note yet.`}</h1>
      <p class="lede">{d.state === 'writing' ? (slow(d) ? 'This is taking longer than usual. The note appears here when it is ready; you can leave and come back.' : 'It takes about a minute. The facts are ready now.') : d.state === 'stopped' ? 'Nothing was written down. The facts are ready now, and you can ask again.' : factsNow && read?.line ? read.line : d.state === 'thin' ? 'A note needs enough facts with a source to rest on. What Mandate did find is on this page, with what it could not check.' : d.state === 'limit' ? `${d.line ?? 'No new notes until 00:00 UTC.'} The facts are ready now.` : 'A note is a call for the next 7 days, the case for, the case against and what would prove it wrong. It takes about a minute.'}</p>
    </header>
  {:else}
    <header class="mast">
      {@render idline(d, true)}
      {#if call && !call.stands && call.off_since}
        <div class="offbar" role="status"><Mark st="broken" word="This call no longer stands." /><span>A condition it depends on broke on {dd(call.off_since)}.{stage === 'marked' && call.result ? ` The call was marked ${call.result.right ? 'right' : 'wrong'} on ${dd(call.result.at)}.` : stage === 'due' ? ` ${dueLine(call.due_at)}` : call.due_at ? ` The call is still checked on ${dd(call.due_at)}.` : ''}</span>{#if offCond}{@const oc = offCond.n}<button class="btn sm" onclick={() => openCond(oc)}>See what broke</button>{/if}</div>
      {/if}
      <h1 class="h1">{says}</h1>
      {#if note?.headline}<p class="lede">{note.headline}</p>{/if}
      {#if d.writing_since}<p class="lede" role="status">Mandate is writing a new note on {sym}. It takes about a minute, and the new note appears here when it is ready.</p>{/if}
      {#if note}
        <p class="byline">
          {#if researchAt && bylineWords(null, nextAt)}<span>{bylineWords(null, nextAt)}</span>{/if}
          <span>The same for everyone who opens {sym}</span>
          <span>{note.written_at ? `Note of ${ddy(note.written_at)}, ${ddt(note.written_at).split(', ')[1]}` : 'The note'}</span>
          {#if d.versions.length > 1}<a href="#earlier">Earlier notes ({d.versions.length - 1})</a>{/if}
          <a href="#rail">{d.facts.length} facts</a>
        </p>
      {/if}
      {#if call}
        <div class="gauges">
          <div><span class="lab">The call, for 7 days</span><p class="v">{rule}</p>{#if stage === 'marked' && call.result}<p class="s">Marked {call.result.right ? 'right' : 'wrong'} on {dd(call.result.at)}.</p>{:else if stage === 'due'}<p class="s">{dueLine(call.due_at)}</p>{:else if call.due_at}<p class="s">Checked on {dd(call.due_at)}, whatever happens to the conditions.</p>{/if}</div>
          <div>
            <span class="lab">How sure Mandate is</span>
            <p class="v">{call.confidence} <small>of 100</small></p>
            {#if call.confidence_before != null && call.confidence_before !== call.confidence}
              <div class="track" role="img" aria-label="{call.confidence} of 100, {call.confidence_before} before the case against was weighed"><span class="fill" style="width:{call.confidence}%"></span><span class="tick" style="left:{call.confidence_before}%"></span></div>
              <p class="s">It was {call.confidence_before} before the case against was weighed.</p>
            {:else}
              <div class="track" role="img" aria-label="{call.confidence} of 100"><span class="fill" style="width:{call.confidence}%"></span></div>
            {/if}
          </div>
          <div>
            {#if call.result}
              {@const r = call.result}
              <span class="lab">After 7 days</span>
              <p class="v">Ended {vs(r.points, bench)}</p>
              <div class="track" role="img" aria-label="Ended {vs(r.points, bench)}; the band is {band}% either side"><span class="band" style="left:{pos(-band)}%;width:{pos(band) - pos(-band)}%"></span><span class="dot" style="left:{pos(r.points)}%"></span></div>
              <div class="scale"><span>15% behind</span><span>level</span><span>15% ahead</span></div>
              <p class="s"><Mark st={r.right ? 'holds' : 'broken'} word={r.right ? 'Right' : 'Wrong'} /></p>
            {:else if stage === 'due'}
              <span class="lab">After 7 days</span>
              <p class="v">No result yet</p><p class="s">{dueLine(call.due_at)}</p>
            {:else if d.so_far && day >= 1}
              <span class="lab">So far, day {day} of 7</span>
              <p class="v">{cap(vs(d.so_far.points, bench))}</p>
              <div class="track" role="img" aria-label="{vs(d.so_far.points, bench)}; the band is {band}% either side"><span class="band" style="left:{pos(-band)}%;width:{pos(band) - pos(-band)}%"></span><span class="dot" style="left:{pos(d.so_far.points)}%"></span></div>
              <div class="scale"><span>15% behind</span><span>level</span><span>15% ahead</span></div>
            {:else if day < 1}
              <span class="lab">So far, day 0 of 7</span>
              <p class="v">Checked for the first time on {dd(firstCheck)}</p>
            {:else if d.vs_bench_7d}
              <span class="lab">The last 7 days</span>
              <p class="v">{cap(vs(d.vs_bench_7d.points, d.vs_bench_7d.benchmark))}</p>
              <div class="track" role="img" aria-label="{vs(d.vs_bench_7d.points, d.vs_bench_7d.benchmark)}; the band is {band}% either side"><span class="band" style="left:{pos(-band)}%;width:{pos(band) - pos(-band)}%"></span><span class="dot" style="left:{pos(d.vs_bench_7d.points)}%"></span></div>
              <div class="scale"><span>15% behind</span><span>level</span><span>15% ahead</span></div>
            {:else}
              <span class="lab">So far, day {day} of 7</span>
              <p class="v">No number yet</p>{#if call.due_at}<p class="s">The call is checked on {dd(call.due_at)}.</p>{/if}
            {/if}
          </div>
        </div>
      {/if}
    </header>
  {/if}
  {#if JUMP.length > 2}<nav class="jump" aria-label="On this page">{#each JUMP as [href, label] (href)}<a class="chip" {href}>{label}</a>{/each}</nav>{/if}

  <div class="cols">
    <article class="note-col">
      {#if noNote}
        {#if d.state === 'writing'}
          <ol class="steps">
            <li><Icon name="check" /><span>Gathered {d.facts.length} facts</span></li>
            <li><Icon name="clock" /><span><b>Writing the case for, the case against and the conditions</b></span></li>
            <li class="todo"><Icon name="dash" /><span>Checking every claim and every number against the facts</span></li>
          </ol>
        {:else}
          <p class="back">
            {#if d.state === 'none'}<button class="btn go lg" disabled={startBusy} onclick={() => start()}>Write the note on {sym}</button>{:else if d.state === 'stopped'}<button class="btn go lg" disabled={startBusy} onclick={() => start()}>Try again</button>{/if}
            <a class="btn" class:lg={d.state === 'none' || d.state === 'stopped'} href={view.home}>{view.address ? 'Back to your coins' : 'Enter another coin'}</a>
          </p>
          {#if startErr}<p class="err" role="alert">{startErr}</p>{/if}
          {#if d.state === 'none'}<p class="note">Anyone can ask for a note. It is written once and is the same for everyone who opens this coin.</p>{/if}
        {/if}
        {#if subjectId && !r}{@render rwait()}{/if}
        {@render over()}
        {#if r}<Price market={r.market} {sym} /><Cases call={r.report?.call} />{/if}
        {@render longer()}
        <Yours {sym} mint={d.mint} {subjectId} canDive={!!read && wantsDive(read.sections.research)} diveAgain={read ? diveAgainWords(read.sections.research) : ''} few={d.state === 'thin'} />
        {#if r}{@render shared(r, d)}{/if}
        {@render chain()}
      {:else if note}
        {#if subjectId && !r}{@render rwait()}{/if}
        {@render over()}
        {#if r}<Price market={r.market} {sym} />{/if}
        <section class="sec" id="case">
          <header><h2 class="h2">The case for</h2><span class="by">Each number opens the fact it rests on</span></header>
          {#if note.case_for.length}<ol class="claims">{#each note.case_for as c, i (i)}<li><span>{c.text} <span class="nw">{#each c.facts as n (n)}{@render cite(n)}{/each}</span></span></li>{/each}</ol>
          {:else}<p class="none">No claim on this side survived the checks.</p>{/if}
        </section>
        <section class="sec">
          <header><h2 class="h2">The case against</h2></header>
          {#if note.case_against.length}<ol class="claims">{#each note.case_against as c, i (i)}<li><span>{c.text} <span class="nw">{#each c.facts as n (n)}{@render cite(n)}{/each}</span></span></li>{/each}</ol>
          {:else}<p class="none">No claim on this side survived the checks.</p>{/if}
          <p class="note">Every claim cites a numbered fact. A claim with no fact behind it is taken out before the note is kept.</p>
        </section>
        {#if weekWays.length}
          <section class="sec">
            <header><h2 class="h2">How the week could go</h2><span class="by">Mandate's own chances, adding to 100</span></header>
            <ul class="rows ways">{#each weekWays as w, i (i)}<li class:said={i === 0}><span class="w">{w.text}{#if i === 0}<span class="tag">The call</span>{/if}<small>{w.why}</small></span><span class="bar"><i style="width:{w.chance}%"></i></span><span class="pc">{w.chance}%</span></li>{/each}</ul>
          </section>
        {/if}
        {#if r}<Cases call={r.report?.call} />{/if}
        {#if d.conditions.length}
          <section class="sec" id="conditions">
            <header><h2 class="h2">What would prove it wrong</h2><span class="by">{d.daily_checks ? `${d.daily_checks} daily ${d.daily_checks === 1 ? 'check' : 'checks'} · last ${ddt(d.last_check_at)}` : `First check on ${dd(firstCheck)}, from ${hour} UTC`}</span></header>
            <ul class="rows conds">
              {#each d.conditions as k (k.n)}
                <!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
                <li class:broken={k.state === 'broken'} tabindex="0" role="button" aria-current={cond === k.n ? 'true' : undefined} aria-label="{k.text}: {stWord(k) ?? k.state}" onclick={() => openCond(k.n)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), openCond(k.n))}>
                  <span><span class="c">{k.text}</span><span class="m">{#if k.weight}<b>{k.weight}</b> · {/if}{d.checked_daily === false && k.kind !== 'event' ? 'Read once a day until the last check' : how(k)}{k.limit_text ? ` · Limit ${lower(k.limit_text)}` : ''}</span></span>
                  <span class="days">
                    <span class="cells"><Cell st="w" />{#each k.checks as c (c.at)}<Cell st={c.state} title="{dd(c.at)}: {c.display || c.reason || ''}" />{/each}</span>
                    <span class="dl"><span>{written?.getUTCDate() ?? ''}</span>{#each k.checks as c, i (c.at)}<span>{(i + 1) % 2 === 0 || k.checks.length < 4 ? new Date(c.at).getUTCDate() : ''}</span>{/each}</span>
                  </span>
                  <span class="st"><Mark st={k.state} /><small>{k.state === 'out' ? `${k.streak} of ${k.persistence} checks in a row · ` : ''}{k.state === 'broken' && k.broken_at ? `on ${dd(k.broken_at)} · ` : ''}{k.checks.length ? k.now : k.at_freeze}</small></span>
                </li>
              {/each}
            </ul>
            <p class="note">One mark a day: the pen is the day the note was written. A condition is broken only after 2 or 3 checks in a row outside its limit. Select a condition to see its numbers. Mandate only writes down and checks. It never trades.</p>
          </section>
        {/if}
        {#if d.risks?.length || d.open_questions?.length}
          <section class="sec">
            <header><h2 class="h2">Risks and open questions</h2></header>
            <div class="two">
              {#if d.risks?.length}<div><p class="sub">Risks the note names</p><ul class="plain">{#each d.risks.filter((r) => readerLines([r.text]).length) as r, i (i)}<li>{readerLines([r.text])[0]} {#each r.facts as n (n)}{@render cite(n)}{/each}</li>{/each}</ul></div>{/if}
              {#if d.open_questions?.length}<div><p class="sub">What Mandate does not know</p><ul class="plain">{#each readerLines(d.open_questions) as t, i (i)}<li>{t}</li>{/each}</ul></div>{/if}
            </div>
          </section>
        {/if}
        {@render longer()}
        <Yours {sym} mint={d.mint} {subjectId} canDive={!!read && wantsDive(read.sections.research)} diveAgain={read ? diveAgainWords(read.sections.research) : ''} />
        <section class="sec">
          <header><h2 class="h2">What happened since the note</h2></header>
          <ul class="rows ev">
            {#each d.events as e, i (i)}<li><span class="d">{dd(e.at)}</span><Mark st={e.state} word={e.head} /><span class="tx">{e.text}</span></li>{/each}
            {#if !d.events.length}<li class="quiet"><span class="d"></span><span class="tx">Nothing has changed state since the note was written.</span></li>{/if}
            <li><span class="d">{dd(note.written_at)}</span><span class="mk holds"><Icon name="pen" />Note written</span><span class="tx">A new note, with {d.conditions.length} {d.conditions.length === 1 ? 'condition' : 'conditions'}.</span></li>
          </ul>
        </section>
        {#if r}{@render shared(r, d)}{/if}
        {@render chain()}
        {#if d.sure_parts?.length && call}
          <section class="sec">
            <header><h2 class="h2">How "{call.confidence} of 100" adds up</h2><span class="by">For the 7-day call</span></header>
            <ul class="rows parts">{#each d.sure_parts as p (p.label)}<li><span>{p.label}</span><span class="bar"><i style="width:{(p.points / p.max) * 100}%"></i></span><span class="n"><b>{p.points}</b> of {p.max}</span></li>{/each}</ul>
          </section>
        {/if}
        <section class="sec" id="earlier">
          <header><h2 class="h2">Every note on {sym}</h2><a class="more" href="/record">The full record</a></header>
          <ul class="rows ver">
            {#each d.versions as v (v.version)}
              <li>
                <span><b>{v.written_at ? `Note of ${dd(v.written_at)}` : 'Note'}</b>{#if v.current}<span class="cur">This page</span>{/if}</span>
                <span>{v.said_words} · {v.confidence} of 100<small class="faint blk">{ddt(v.written_at)}</small>{#if v.what_changed?.length}<ul>{#each v.what_changed as c, i (i)}<li>{c}</li>{/each}</ul>{/if}</span>
                <span>{#if v.result}<Mark st={v.result.right ? 'holds' : 'broken'} word={v.result.right ? 'Right' : 'Wrong'} /><small class="faint blk">ended {vs(v.result.points, bench)}</small>{:else if v.due_at && Date.parse(v.due_at) <= Date.now()}<span class="muted">Week ended {dd(v.due_at)}</span><small class="faint blk">marked when the closing prices are in</small>{:else if v.due_at}<span class="muted">Checked on {dd(v.due_at)}</span>{/if}</span>
              </li>
            {/each}
          </ul>
          <p class="note">Mandate never rewrites a note. It writes a new note at most once a day for a coin, and only when its facts have moved enough to matter.</p>
        </section>
      {/if}
      <div class="footd"><Foot extra={d.record_since ? `Mandate's record on ${sym} starts on ${ddy(d.record_since)}` : ''} /></div>
    </article>
    <aside class="rail" id="rail" aria-label={noNote ? 'The facts' : 'The evidence'} bind:this={rail}>
      {#if cond != null && d.conditions.find((c) => c.n === cond)}
        {@const k = d.conditions.find((c) => c.n === cond)!}
        <div class="body"><button class="backb" onclick={() => (cond = null)}><Icon name="left" />Back to the facts</button>{@render condDetail(k, d)}</div>
      {:else if factsNow && read}
        <!-- the coin's answer predates the facts: the sections on the page hold them, so this panel does not count 0 -->
        <header><div class="t"><h2 class="h2">The facts</h2></div><p class="s">The facts Mandate read on {sym} are in the sections on this page, each with its source. A note is written from them once Mandate researches {sym}.</p></header>
      {:else}
        {@render facts(d)}
      {/if}
    </aside>
  </div>
  <div class="footp"><Foot extra={d.record_since ? `Mandate's record on ${sym} starts on ${ddy(d.record_since)}` : ''} /></div>
{/if}

{#if sheet && d}
  {#if sheet.kind === 'fact' && fact(sheet.n)}
    {@const f = fact(sheet.n)!}
    <Sheet label={f.label} onclose={() => (sheet = null)}>
      <p class="eyebrow">Fact {f.n} · {GROUP_NAME[f.group]}</p>
      <h3 class="sh">{f.label}</h3>
      {#if f.display}<p class="sv">{f.display}</p>{/if}
      <div class="smore">{@render factMore(f)}</div>
    </Sheet>
  {:else if sheet.kind === 'cond' && d.conditions.find((c) => c.n === sheet?.n)}
    {@const k = d.conditions.find((c) => c.n === sheet?.n)!}
    <Sheet label={k.text} onclose={() => (sheet = null)}>{@render condDetail(k, d)}</Sheet>
  {/if}
{/if}
{#if stored && d}<SourceSaid base={d.facts_base} hash={stored} onclose={() => (stored = null)} />{/if}

<style>
  .asof { font-size: 13.5px; font-weight: 400; }
  .sk { background: var(--sunk); border-radius: 4px; }
  .sk.h { height: 40px; max-width: 520px; margin-top: 18px; }
  .sk.h.short { max-width: 340px; margin: 10px 0 14px; }
  .sk.line { height: 12px; }
  .sk.line.t { width: 160px; margin-bottom: 16px; }
  .sk.row { height: 44px; margin-top: 10px; }
  .skr { padding: 20px; }
  .none .btn { margin-left: 8px; }
  @media (prefers-reduced-motion: no-preference) {
    .sk { animation: skp 1.4s ease-in-out infinite; }
    @keyframes skp { 50% { opacity: 0.55; } }
  }
  .jump { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 18px; }
  .jump .chip { height: 28px; font-size: 13px; font-weight: 500; }
  .note-col :global(.sec) { scroll-margin-top: 80px; }
  .lv > li { grid-template-columns: minmax(0, 1fr) 220px; align-items: center; }
  .lv .c { font: 400 17px/1.4 var(--serif); }
  .lv .m { display: block; font: 400 13px var(--sans); color: var(--ink-3); margin-top: 3px; }
  .lv .m b { color: var(--ink-2); font-weight: 600; }
  .lv .st small { display: block; color: var(--ink-3); font-size: 13px; margin-top: 2px; }
  .lv li.broken { background: var(--red-wash); box-shadow: -12px 0 0 var(--red-wash), 12px 0 0 var(--red-wash); }
  .dvs > a { grid-template-columns: 140px 1fr 16px; align-items: center; }
  .dvs :global(.ic) { width: 14px; height: 14px; color: var(--ink-3); }
  .h1.solo { margin: 14px 0; max-width: 22ch; }
  .h1.wide { max-width: 24ch; }
  .deadrows { max-width: 640px; margin-top: 24px; }
  .deadrows li { grid-template-columns: 1fr auto; padding: 12px 0; }
  .again { max-width: 640px; margin-top: 28px; }
  /* Masthead: the note's head. */
  .mast .id { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
  .mast .id .sym { font: 700 15px var(--sans); letter-spacing: 0.04em; }
  .mast .id .acts { margin-left: auto; display: flex; gap: 8px; }
  .mast .held { font-size: 14px; }
  .mast .h1 { margin: 18px 0 12px; max-width: 22ch; }
  .mast .byline { margin-top: 14px; font-size: 13px; color: var(--ink-3); display: flex; gap: 6px 18px; flex-wrap: wrap; }
  .offbar { margin-top: 18px; padding: 12px 16px; background: var(--red-wash); border-left: 3px solid var(--red-solid); display: flex; gap: 12px; align-items: center; flex-wrap: wrap; }
  .gauges { display: grid; grid-template-columns: 1.1fr 1fr 1fr; margin-top: 28px; border-top: 1px solid var(--ink); border-bottom: 1px solid var(--ink); }
  .gauges > div { padding: 16px 24px 18px 0; min-width: 0; }
  .gauges > div + div { padding-left: 24px; border-left: 1px solid var(--rule); }
  .gauges .lab { font-size: 13px; color: var(--ink-3); }
  .gauges .v { font: 500 26px/1.2 var(--serif); margin-top: 4px; letter-spacing: -0.01em; }
  .gauges .v small { font: 400 14px var(--sans); color: var(--ink-2); letter-spacing: 0; }
  .gauges .s { font-size: 13px; color: var(--ink-2); margin-top: 6px; }
  .track { position: relative; height: 8px; margin: 12px 0 4px; background: var(--sunk); border-radius: 4px; }
  .track .fill { position: absolute; left: 0; top: 0; bottom: 0; background: var(--ink); border-radius: 4px; }
  .track .tick { position: absolute; top: -4px; bottom: -4px; width: 2px; background: var(--ink-3); }
  .track .band { position: absolute; top: 0; bottom: 0; background: var(--rule-2); }
  .track .dot { position: absolute; top: 50%; width: 12px; height: 12px; margin: -6px 0 0 -6px; border-radius: 50%; background: var(--ink); box-shadow: 0 0 0 2px var(--paper); }
  .scale { display: flex; justify-content: space-between; font-size: 11.5px; color: var(--ink-3); }

  .cols { display: grid; grid-template-columns: minmax(0, 1fr) 440px; gap: 56px; align-items: start; }
  .note-col .sec:first-child { margin-top: 36px; }
  .back { margin-top: 28px; display: flex; gap: 10px; flex-wrap: wrap; }
  .footp { display: none; }
  .none { padding: 14px 0; border-bottom: 1px solid var(--rule); color: var(--ink-2); }
  .nw { white-space: nowrap; }
  .blk { display: block; }
  .claims { list-style: none; margin: 0; padding: 0; counter-reset: c; }
  .claims li { counter-increment: c; display: grid; grid-template-columns: 28px 1fr; padding: 14px 0; border-bottom: 1px solid var(--rule); font: 400 17px/1.55 var(--serif); }
  .claims li::before { content: counter(c); font: 600 12px/26px var(--sans); color: var(--ink-3); }
  .ways > li { grid-template-columns: 1fr 150px 44px; align-items: center; }
  .ways .w { font: 400 17px/1.4 var(--serif); }
  .ways small { display: block; font: 400 13.5px/1.45 var(--sans); color: var(--ink-2); margin-top: 2px; }
  .ways .bar { height: 8px; background: var(--sunk); border-radius: 4px; overflow: hidden; }
  .ways .bar i { display: block; height: 100%; background: var(--ink-2); }
  .ways li.said .bar i { background: var(--ink); }
  .ways .pc { text-align: right; font-weight: 600; }
  .ways .tag { border: 0; padding: 0; margin-left: 8px; }
  /* conditions */
  .conds > li { grid-template-columns: minmax(0, 1fr) auto 150px; align-items: center; cursor: pointer; }
  .conds > li:hover, .conds > li[aria-current='true'] { background: var(--sunk); }
  .conds .c { font: 400 17px/1.4 var(--serif); }
  .conds .m { display: block; font: 400 13px var(--sans); color: var(--ink-3); margin-top: 3px; }
  .conds .m b { color: var(--ink-2); font-weight: 600; }
  .conds .st small { display: block; color: var(--ink-3); font-size: 13px; font-weight: 400; margin-top: 2px; }
  .conds li.broken { background: var(--red-wash); box-shadow: -12px 0 0 var(--red-wash), 12px 0 0 var(--red-wash); }
  .conds .days { display: grid; gap: 3px; }
  .conds .dl { display: flex; gap: 3px; font-size: 10.5px; color: var(--ink-3); }
  .conds .dl span { width: 22px; text-align: center; }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 0 40px; }
  .plain { list-style: none; margin: 0; padding: 0; }
  .plain li { padding: 12px 0; border-bottom: 1px solid var(--rule); font: 400 16px/1.5 var(--serif); }
  .sub { font: 600 13px var(--sans); color: var(--ink-2); padding: 14px 0 6px; }
  .divesay { font-size: 16px; padding: 14px 0 4px; }
  .ev > li { grid-template-columns: 76px 170px 1fr; }
  .ev > li.quiet { grid-template-columns: 76px 1fr; }
  .ev .d { color: var(--ink-3); font-size: 14px; }
  .ev .tx { color: var(--ink-2); }
  .ver > li { grid-template-columns: 90px 1fr 170px; }
  .ver .cur { font: 600 11px var(--sans); letter-spacing: 0.06em; text-transform: uppercase; color: var(--ink-3); display: block; }
  .ver ul { margin: 6px 0 0; padding-left: 18px; color: var(--ink-2); font-size: 14px; }
  .parts > li { grid-template-columns: 1fr 140px 60px; align-items: center; }
  .parts .bar { height: 6px; background: var(--sunk); border-radius: 3px; }
  .parts .bar i { display: block; height: 100%; background: var(--ink); border-radius: 3px; }
  .parts .n { text-align: right; }

  /* the evidence column */
  .rail { scroll-margin-top: 80px; position: sticky; top: calc(var(--bar) + 20px); max-height: calc(100vh - var(--bar) - 40px); overflow: auto; margin-top: 36px; background: var(--sheet); border: 1px solid var(--rule-2); border-radius: var(--r-lg); scroll-behavior: smooth; }
  .rail > header { position: sticky; top: 0; z-index: 2; background: var(--sheet); padding: 16px 20px 12px; border-bottom: 1px solid var(--ink); }
  .rail > header .t { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; }
  .rail > header .cnt { font-size: 13px; }
  .rail > header .s { font-size: 13px; color: var(--ink-3); margin-top: 2px; }
  .rail > header .fl { display: flex; gap: 6px; margin-top: 12px; }
  .rail .chip { height: 26px; font-size: 13px; padding: 0 10px; }
  .rail .body { padding: 0 20px 20px; }
  .chk { list-style: none; margin: 0; padding: 0; }
  .chk li { display: grid; grid-template-columns: 124px 1fr; gap: 10px; padding: 9px 0; border-bottom: 1px solid var(--rule); font-size: 14px; }
  .chk small { display: block; color: var(--ink-3); font-size: 13px; font-weight: 400; }
  .grp { font: 600 12px var(--sans); letter-spacing: 0.08em; text-transform: uppercase; color: var(--ink-3); padding: 22px 0 6px; border-bottom: 1px solid var(--rule-2); display: flex; justify-content: space-between; }
  .nonum { padding: 10px 0; border-bottom: 1px solid var(--rule); color: var(--ink-3); font-size: 14px; }
  .fact { border-bottom: 1px solid var(--rule); }
  .fact > button, .fact > a { display: grid; grid-template-columns: 28px 1fr auto; gap: 8px; width: 100%; padding: 10px 0; border: 0; background: none; text-align: left; align-items: baseline; color: var(--ink); text-decoration: none; }
  .fact > button:hover .lb, .fact > a:hover .lb { text-decoration: underline; text-underline-offset: 3px; }
  .fact .n { display: inline-grid; place-items: center; min-width: 22px; height: 19px; border: 1px solid var(--rule-2); border-radius: 4px; font: 600 11.5px var(--sans); color: var(--ink-2); }
  .fact.used .n { background: var(--ink); border-color: var(--ink); color: var(--sheet); }
  .fact .lb small { display: block; color: var(--ink-3); font-size: 12.5px; margin-top: 1px; }
  .fact .val { font-weight: 600; text-align: right; max-width: 150px; }
  .fact.news > a { grid-template-columns: 1fr 16px; padding-left: 36px; }
  .fact.news .lb { font: 400 15px/1.4 var(--serif); }
  .fact.news small { font-family: var(--sans); }
  .fact.news :global(.ic) { color: var(--ink-3); width: 13px; height: 13px; }
  .fact.hot { background: var(--green-wash); box-shadow: -20px 0 0 var(--green-wash), 20px 0 0 var(--green-wash); }
  .fact .more { padding: 2px 0 14px 36px; font-size: 13.5px; }
  .kv { display: grid; grid-template-columns: 96px 1fr; gap: 4px 10px; margin: 0; }
  .kv dt { color: var(--ink-3); }
  .kv dd { margin: 0; overflow-wrap: anywhere; }
  .said { margin-top: 10px; }
  .linkb { border: 0; background: none; padding: 0; color: var(--green); text-decoration: underline; text-underline-offset: 3px; text-decoration-thickness: 1px; }
  .usedin { margin: 10px 0 0; padding-left: 16px; color: var(--ink-2); }
  .unused { margin-top: 8px; }
  .spark { display: block; margin: 8px 0; }
  .sparknote { font-size: 12px; margin-bottom: 8px; }
  .gaps { list-style: none; margin: 0; padding: 0; }
  .gaps li { padding: 10px 0; border-bottom: 1px solid var(--rule); font-size: 14px; }
  .gaps small { display: block; color: var(--ink-3); }
  .xline { font-size: 13.5px; color: var(--ink-2); padding: 12px 0; border-bottom: 1px solid var(--rule); }
  /* An open condition. */
  .kd h3 { font: 500 22px/1.25 var(--serif); margin: 4px 0 8px; }
  .backb { display: inline-flex; align-items: center; gap: 6px; border: 0; background: none; color: var(--green); padding: 16px 0 12px; font-weight: 600; }
  .kd .chart { margin: 14px 0; padding: 10px; background: var(--sunk); border-radius: var(--r); }
  .kd h4 { font: 600 13px var(--sans); color: var(--ink-2); margin: 18px 0 4px; }
  .kd p { font-size: 14.5px; }
  .kd table { width: 100%; border-collapse: collapse; margin-top: 4px; font-size: 14px; }
  .kd td { padding: 7px 0; border-bottom: 1px solid var(--rule); }
  .kd td:last-child { text-align: right; }
  .kd .tofact { margin-top: 16px; }
  .steps { list-style: none; margin: 20px 0 0; padding: 0; max-width: 560px; }
  .steps li { display: grid; grid-template-columns: 28px 1fr; gap: 8px; padding: 12px 0; border-bottom: 1px solid var(--rule); align-items: center; }
  .steps li.todo { color: var(--ink-3); }
  .sh { font: 500 20px/1.3 var(--serif); margin: 8px 0 4px; }
  .sv { font: 600 22px var(--sans); }
  .smore { font-size: 14px; margin-top: 10px; }
  .crumb { font-size: 14px; color: var(--ink-3); margin: 4px 0 10px; }
  .crumb a { color: inherit; text-decoration: underline; text-decoration-color: var(--rule-2); text-underline-offset: 3px; }
  .crumb a:hover { color: var(--ink); }
  .crumb .here { color: var(--ink); font-weight: 600; }
  .crumb .back { display: none; }
  @media (max-width: 640px) { .crumb .back { display: inline; } .crumb .sep, .crumb .here { display: none; } }
  @media (max-width: 1100px) { .cols { grid-template-columns: minmax(0, 1fr) 380px; gap: 36px; } }
  @media (max-width: 860px) {
    .footd { display: none; }
    .jump { flex-wrap: nowrap; overflow-x: auto; margin-right: -20px; padding-right: 20px; scrollbar-width: none; }
    .jump .chip { flex: none; }
    .lv > li { grid-template-columns: 1fr; gap: 8px; }
    .footp { display: block; }
    .cols { display: block; }
    .gauges { grid-template-columns: 1fr; }
    .gauges > div + div { padding-left: 0; border-left: 0; border-top: 1px solid var(--rule); }
    .mast .id .acts { margin-left: 0; width: 100%; flex-wrap: wrap; }
    .mast .id .acts .btn { flex: 1; }
    .rail { position: static; max-height: none; overflow: visible; border: 0; border-radius: 0; background: none; margin-top: 44px; }
    .rail > header { position: static; background: none; padding: 0 0 12px; }
    .rail .body { padding: 0; }
    .fact.hot { box-shadow: none; }
    .ways > li { grid-template-columns: 1fr 44px; }
    .ways .bar { display: none; }
    .conds > li { grid-template-columns: 1fr; gap: 10px; }
    .conds li.broken { box-shadow: -20px 0 0 var(--red-wash), 20px 0 0 var(--red-wash); }
    .two { grid-template-columns: 1fr; }
    .ev > li { grid-template-columns: 64px 1fr; }
    .ev .tx { grid-column: 1 / -1; }
    .ver > li { grid-template-columns: 1fr 1fr; }
    .parts > li { grid-template-columns: 1fr 50px; }
    .parts .bar { display: none; }
    .claims li { font-size: 16.5px; }
  }
</style>
