<!-- Research: the coins with research for the wallet in view, their deep dives, and the changes since your last visit.
     The top names the wallet, with Change for the wallet menu.
     Your own questions show only on your own wallet, signed in. Other visitors see only the shared research.
     With no wallet in view: the two ways in, and the coins this browser opened with research from this week, dated by when you opened them.
     A date on this page is always your own: when you opened, listed or asked. Never when the research was done.
     The page never shows a coin that the visitor did not bring. -->
<script lang="ts">
  import { app } from '$lib/state/app.svelte';
  import { view } from '$lib/state/view.svelte';
  import { ApiError } from '$lib/api';
  import { limitOf, resetWords } from '$lib/limits';
  import { short, usd } from '$lib/format';
  import { dd, ddt, ddy } from '$lib/desk';
  import { getHoldings, type HoldingsPage } from '$lib/holdings';
  import { getAsks, getReport, walletDives, walletSubjects, type Ask, type DiveRow, type ReportAnswer, type SubjectListRow } from '$lib/research/api';
  import { benchWord, DIVE_MARK, FOUR, ratingWord, RESEARCHERS, rowState } from '$lib/research/words';
  import Icon from '$lib/kit/Icon.svelte';
  import Mark from '$lib/kit/Mark.svelte';
  import Foot from '$lib/kit/Foot.svelte';
  import Lookup from '$lib/kit/Lookup.svelte';
  import WhoseLine from '$lib/kit/WhoseLine.svelte';
  import { openedCoins } from '$lib/research/opened';
  import { api } from '$lib/api';

  const addr = $derived(view.address);
  const mine = $derived(view.mine);
  let coins = $state<SubjectListRow[] | null>(null);
  let dives = $state<DiveRow[]>([]);
  let hold = $state<HoldingsPage | null>(null);
  let reports = $state<Record<string, ReportAnswer>>({});
  let asks = $state<{ id: string; ask: Ask }[]>([]);
  let err = $state('');
  let last = $state<string | null>(null);

  // With no wallet: the coins this browser opened with shared research from this week (GET /api/research/recent).
  // Each row carries only your own date: when this browser opened it, or (signed in) when your wallet listed it, asked about it or asked for its research.
  type Recent = { mint: string; symbol?: string | null; name?: string | null; yours_at?: string | null; yours?: 'list' | 'asked' | 'dive' | null; opened_at?: string | null };
  let recent = $state<Recent[]>([]);
  $effect(() => {
    if (addr) return;
    // Only coins this browser opened. The page never lists a coin that the visitor did not bring, whatever the read sends.
    const opened = new Map(openedCoins().map((c) => [c.mint, c.at]));
    if (!opened.size) return void (recent = []);
    const at = (c: Recent) => Date.parse(c.opened_at ?? '') || 0;
    api<{ coins?: Recent[] }>(`/api/research/recent?mints=${encodeURIComponent([...opened.keys()].join(','))}`).then(
      (x) => (recent = (x?.coins ?? []).filter((c) => c.mint && opened.has(c.mint)).map((c) => ({ ...c, opened_at: opened.get(c.mint) || null })).sort((a, b) => at(b) - at(a)).slice(0, 8)),
      () => (recent = [])
    );
  });
  /** A day in your own words: "today", "yesterday" or "9 Dec". */
  const dayWords = (iso: string) => {
    const t = new Date(iso), now = new Date(), y = new Date(now.getTime() - 864e5);
    return t.toDateString() === now.toDateString() ? 'today' : t.toDateString() === y.toDateString() ? 'yesterday' : dd(iso);
  };
  /** Your own step on a coin, with its day: "Opened today", "Added to your list 9 Dec". Empty when there is none. */
  const yoursWords = (c: Recent) =>
    c.opened_at ? `Opened ${dayWords(c.opened_at)}` : c.yours_at && c.yours ? `${{ list: 'Added to your list', asked: 'You asked about it', dive: 'You asked for research' }[c.yours]} ${dayWords(c.yours_at)}` : '';
  // Signed in on your own wallet: your other coins with research, such as a listed coin or a coin you asked about.
  // Also your questions on them.
  type Q = { key: string; sym: string; href: string; question: string; at: string; status: string };
  type MineAsk = { id: string; state: string; question: string; asked_at: string };
  let own = $state<Recent[]>([]);
  let ownAsks = $state<Q[]>([]);
  /** The reason for research on each of your other coins: on your list, or your question. */
  let ownWhy = $state<Record<string, 'list' | 'asked' | ''>>({});
  const KEY = (a: string) => `mandate.research.visit.${a}`;
  let run = 0; // each wallet's read is numbered, so an answer from an earlier read is let go
  $effect(() => {
    const a = addr, signed = mine, n = ++run;
    coins = null;
    dives = [];
    hold = null;
    reports = {};
    asks = [];
    own = [];
    ownWhy = {};
    ownAsks = [];
    err = '';
    if (!a) return;
    let seen: string | null = null;
    try {
      seen = localStorage.getItem(KEY(a));
      localStorage.setItem(KEY(a), new Date().toISOString());
    } catch {
      /* private mode: no last visit */
    }
    last = signed && seen ? seen : new Date(Date.now() - 86400000).toISOString();
    walletSubjects(a).then(
      (rows) => {
        if (n !== run) return;
        coins = rows;
        for (const c of rows) {
          if (c.latest_report_id) getReport(c.latest_report_id).then((x) => n === run && (reports = { ...reports, [c.id]: x }), () => {});
          if (signed) getAsks(c.id).then((l) => n === run && l.asks?.length && (asks = [...asks.filter((x) => !l.asks.some((y) => y.id === x.ask.id)), ...l.asks.map((ask) => ({ id: c.id, ask }))]), () => {});
        }
      },
      (e) => n === run && (err = e instanceof ApiError && e.status === 429 ? `You've reached today's limit for lookups. More lookups at ${resetWords(limitOf(e).resets_at)}.` : 'Mandate could not load the research just now. Try again in a minute.')
    );
    walletDives(a).then((rows) => n === run && (dives = rows), () => {});
    if (signed)
      api<{ coins?: Recent[] }>('/api/research/recent').then((x) => {
        if (n !== run) return;
        own = (x?.coins ?? []).filter((c) => c.mint);
        for (const c of own)
          api<{ asks?: MineAsk[]; on_list?: boolean }>(`/api/coin/${encodeURIComponent(c.mint)}/mine`).then((m) => {
            if (n !== run) return;
            ownWhy = { ...ownWhy, [c.mint]: m?.on_list ? 'list' : m?.asks?.length ? 'asked' : '' };
            if (!m?.asks?.length) return;
            const sym = c.symbol || short(c.mint), add = m.asks.map((q): Q => ({ key: q.id, sym, href: `/coin/${encodeURIComponent(c.mint)}#ask-${q.id}`, question: q.question, at: q.asked_at, status: q.state }));
            ownAsks = [...ownAsks.filter((q) => !add.some((y) => y.key === q.key)), ...add];
          }, () => {});
      }, () => {});
    getHoldings(a, last).then((h) => n === run && (hold = h), () => {});
  });

  const rows = $derived([...(hold?.judged ?? []), ...(hold?.listed ?? [])]);
  const held = (mint: string | null) => rows.find((x) => x.mint === mint) ?? null;
  const symOf = (c: SubjectListRow) => held(c.identifier)?.symbol || c.name || short(c.identifier);
  const byId = $derived(new Map((coins ?? []).map((c) => [c.id, c])));
  const coinHref = (c: SubjectListRow | undefined) => (c?.identifier ? `/coin/${encodeURIComponent(c.identifier)}` : '/research');
  // The wallet's order: biggest holding first. A coin not in the wallet, entered by name, comes after.
  const ordered = $derived([...(coins ?? [])].sort((a, b) => (held(b.identifier)?.value_usd ?? -1) - (held(a.identifier)?.value_usd ?? -1)));
  const openDive = (id: string) => dives.find((d) => d.subject_id === id && ['running', 'waiting', 'unfinished'].includes(rowState(d)));
  const ownExtra = $derived(own.filter((c) => !(coins ?? []).some((s) => s.identifier === c.mint)));
  const total = $derived((coins?.length ?? 0) + ownExtra.length);
  // Each of your questions, from the research subjects and your other coins, one time, newest first.
  const qs = $derived(
    [
      ...asks.map(({ id, ask }): Q => ({ key: ask.id, sym: symOf(byId.get(id)!), href: `${coinHref(byId.get(id))}#ask-${ask.id}`, question: ask.question, at: ask.created_at, status: ask.status })),
      ...ownAsks.filter((q) => !asks.some((x) => x.ask.id === q.key))
    ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at))
  );

  type Change = { at: string; sym: string; head: string; text: string; href: string };
  const changed = $derived.by((): Change[] => {
    if (!last || !coins) return [];
    const t = Date.parse(last), out: Change[] = [];
    for (const d of dives) {
      const c = byId.get(d.subject_id ?? '');
      if (!c) continue;
      const st = rowState(d), href = `/research/deep-dive/${encodeURIComponent(d.id)}`;
      if (d.finished_at && Date.parse(d.finished_at) > t) out.push({ at: d.finished_at, sym: symOf(c), head: st === 'done' ? 'A deep dive finished' : 'A deep dive did not finish', text: st === 'done' ? 'What it found is on the coin\'s page.' : 'Mandate will try again.', href });
      else if (!d.finished_at && Date.parse(d.started_at) > t && st === 'running') out.push({ at: d.started_at, sym: symOf(c), head: 'A deep dive started', text: 'The report appears on the coin\'s page.', href });
    }
    for (const ch of hold?.since?.changes ?? []) out.push({ at: ch.at, sym: ch.symbol, head: ch.state === 'broken' ? 'A condition broke' : ch.state === 'out' ? 'A condition is outside its limit' : 'A change on the note', text: ch.words, href: `/coin/${encodeURIComponent(ch.mint)}#conditions` });
    for (const { id, ask } of asks) if (ask.status === 'done' && ask.finished_at && Date.parse(ask.finished_at) > t) out.push({ at: ask.finished_at, sym: symOf(byId.get(id)!), head: 'Your question was answered', text: `"${ask.question}"`, href: `${coinHref(byId.get(id))}#ask-${ask.id}` });
    return out.sort((a, b) => Date.parse(b.at) - Date.parse(a.at)).slice(0, 12);
  });
  // A coin with research for you always shows, even when the wallet's rules leave it out.
  const leftOut = $derived((hold?.left_out ?? []).filter((x) => !(coins ?? []).some((c) => c.identifier === x.mint) && !own.some((c) => c.mint === x.mint)).length);
  const whyWords = $derived.by(() => {
    const list = ownExtra.filter((c) => ownWhy[c.mint] === 'list').length, asked = ownExtra.filter((c) => ownWhy[c.mint] === 'asked').length;
    if (!ownExtra.length || list + asked < ownExtra.length) return '';
    const parts = [coins?.length ? `${coins.length} you hold` : '', list ? `${list} on your list` : '', asked ? `${asked} you asked about` : ''].filter(Boolean);
    return parts.length > 1 ? `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}` : parts[0] ?? '';
  });
</script>

<svelte:head><title>Research · Mandate</title></svelte:head>

{#snippet five()}
  <div class="five">{#each RESEARCHERS as [k, name, what] (k)}<div><b>{name}</b><span>{what}</span></div>{/each}<div><b>The case against</b><span>A fifth argues against the other four</span></div></div>
{/snippet}

{#if !addr}
  <header class="ph">
    <p class="eyebrow">Research</p>
    <h1 class="h1">Research is done on the coins you bring.</h1>
    <p class="lede">Sign in with your wallet, or enter a wallet's address or a coin. {FOUR}</p>
  </header>
  <div class="door"><Lookup big /></div>
  {#if !app.signedIn}<p class="act"><button class="btn" onclick={() => app.openSignIn()}>Sign in with your wallet</button></p>{/if}
  {#if recent.length}
    <section class="sec" id="recent">
      <header><h2 class="h2">Recently researched</h2><span class="by">Coins you opened that have new research, the last one you opened first</span></header>
      <div class="rows rr">{#each recent as c (c.mint)}<a href="/coin/{encodeURIComponent(c.mint)}"><span class="s">{c.symbol || short(c.mint)}</span><span class="n">{c.name && c.name !== c.symbol ? c.name : ''}</span><span class="d">{yoursWords(c)}</span><Icon name="right" /></a>{/each}</div>
    </section>
  {/if}
  {@render five()}
  <Foot />
{:else if err}
  <WhoseLine before="Research for" />
  <header class="ph"><h1 class="h1">Mandate could not open Research just now.</h1><p class="lede">{err}</p></header><Foot />
{:else if !coins}
  <WhoseLine before="Research for" />
  <p class="wait">Opening the research…</p>
{:else}
  <WhoseLine before="Research for" />
  <header class="ph">
    {#if total}
      <h1 class="h1">Mandate is researching {total} of {mine ? 'your' : "this wallet's"} coins.</h1>
      <p class="lede">{#if whyWords}{whyWords.charAt(0).toUpperCase() + whyWords.slice(1)}.{' '}{/if}{FOUR}{#if leftOut}{' '}{leftOut} {leftOut === 1 ? 'coin in the wallet is' : 'coins in the wallet are'} left out, <a href={view.home}>for the reason shown beside each</a>.{/if}</p>
      <nav class="jump" aria-label="On this page">
        <a class="chip" href="#changed">What changed<span>{changed.length}</span></a><a class="chip" href="#coins">Coins<span>{total}</span></a><a class="chip" href="#dives">Deep dives<span>{dives.length}</span></a>{#if mine}<a class="chip" href="#asks">Your questions<span>{qs.length}</span></a>{/if}
      </nav>
    {:else}
      <h1 class="h1">Mandate is not researching a coin for {mine ? 'you' : 'this wallet'} yet.</h1>
      <p class="lede">Research starts on the coins a wallet holds that have a live market, and on any coin you enter by name or address. {FOUR}</p>
      <p class="act"><a class="btn" href={view.home}>{mine ? 'Open your coins' : "Open this wallet's coins"}<Icon name="right" /></a></p>
    {/if}
  </header>
  {#if !total}
    {@render five()}
  {:else}
    <section class="sec" id="changed">
      <header><h2 class="h2">Since {mine ? 'your last visit' : 'yesterday'}</h2><span class="by">{mine && last ? `You were last here on ${ddt(last)}` : 'The last 24 hours'}</span></header>
      {#if changed.length}
        <div class="rows chg">{#each changed as c, i (i)}<a href={c.href}><span class="d">{ddt(c.at).replace(' UTC', '')}</span><span class="s">{c.sym}</span><span class="h">{c.head}</span><span class="t">{c.text}</span><Icon name="right" /></a>{/each}</div>
      {:else}<p class="empty">Nothing has changed on these coins since {last ? ddt(last) : 'yesterday'}.</p>{/if}
    </section>
    <section class="sec" id="coins">
      <header><h2 class="h2">{mine ? 'Your coins' : "This wallet's coins"} in research</h2><span class="by">The same research for everyone who opens the coin</span></header>
      <div class="rows rc">
        {#each ordered as c (c.id)}
          {@const h = held(c.identifier)}
          {@const rep = reports[c.id]}
          {@const od = openDive(c.id)}
          {@const rating = ratingWord(rep?.call?.direction)}
          <a href={coinHref(c)}>
            <span class="s"><b>{symOf(c)}</b><small>{(h?.name || c.name || '') === symOf(c) ? '' : h?.name || c.name || ''}{h?.value_usd != null ? ` · ${mine ? 'you hold' : 'holds'} ${usd(h.value_usd)}` : ''}</small></span>
            {#if c.latest_report_id}
              <span class="v">{rating ? `${rating} against ${benchWord(rep?.call?.benchmark)}` : 'Research is ready'}<small>{rating && rep?.call?.horizon_days ? `Over ${rep.call.horizon_days} days` : od ? 'A new deep dive is in progress' : 'Open the coin for what it found'}</small></span>
              <span class="e">{#if c.latest_score != null}<b>{Math.round(c.latest_score)}</b> of 100 <small>Evidence strength</small><span class="bar"><i style="width:{Math.max(0, Math.min(100, c.latest_score))}%"></i></span>{/if}</span>
            {:else if od && rowState(od) === 'running'}
              <span class="v">Research is in progress<small>Started {ddt(od.started_at)}</small></span><span class="e"><small>The report appears on the coin's page</small></span>
            {:else if od && rowState(od) === 'unfinished'}
              <span class="v">The last research did not finish<small>Mandate will try again</small></span><span class="e"></span>
            {:else}
              <span class="v">Research has not started yet<small>The report will appear on the coin's page</small></span><span class="e"></span>
            {/if}
            <span class="k">{#if h?.worst}<Mark st={h.worst} /><small>What would prove it wrong</small>{/if}</span>
            <span class="arrow"><Icon name="right" /></span>
          </a>
        {/each}
        {#each ownExtra as c (c.mint)}
          <a href="/coin/{encodeURIComponent(c.mint)}">
            <span class="s"><b>{c.symbol || short(c.mint)}</b><small>{c.name && c.name !== c.symbol ? c.name : ''}</small></span>
            <span class="v">Research is ready<small>{yoursWords(c) || 'Open the coin for what it found'}</small></span><span class="e"></span><span class="k"></span>
            <span class="arrow"><Icon name="right" /></span>
          </a>
        {/each}
      </div>
    </section>
    <section class="sec" id="dives">
      <header><h2 class="h2">Deep dives</h2><span class="by">Each researcher's section, the case against and every source</span></header>
      {#if dives.length}
        <div class="rows dv">
          {#each dives as d (d.id)}
            {@const c = byId.get(d.subject_id ?? '')}
            {@const st = rowState(d)}
            <a href="/research/deep-dive/{encodeURIComponent(d.id)}"><span class="s">{c ? symOf(c) : d.subject || ''}</span><span class="d">{ddy(d.started_at)}</span><span class="t">{st === 'done' ? 'Finished. Open it for each claim and its source.' : st === 'running' ? 'The researchers are at work.' : st === 'waiting' ? 'It will start on its own.' : st === 'empty' ? 'It ended without a report.' : 'Mandate will try again.'}</span><span class="st"><Mark st={DIVE_MARK[st][0]} word={DIVE_MARK[st][1]} /></span><span class="arrow"><Icon name="right" /></span></a>
          {/each}
        </div>
      {:else}<p class="empty">No deep dive has started on these coins yet. Each one appears here when it does.</p>{/if}
    </section>
    {#if mine}
    <section class="sec" id="asks">
      <header><h2 class="h2">Your questions and answers</h2><span class="by">Only you see these</span></header>
      {#if qs.length}
        <div class="rows qa">
          {#each qs as q (q.key)}
            <a href={q.href}><span class="s">{q.sym}</span><span class="q">{q.question}</span><span class="d">Asked {ddt(q.at)}</span><span class="st">{#if q.status === 'done'}<Mark st="holds" word="Answered" />{:else if q.status === 'failed' || q.status === 'cancelled' || q.status === 'unfinished'}<Mark st="unknown" word="Not answered" />{:else}<Mark st="w" word="Being answered" />{/if}</span><span class="arrow"><Icon name="right" /></span></a>
          {/each}
        </div>
        <p class="note">You ask from a coin's page, under Yours. A question and its answer are private to you.</p>
      {:else}<p class="empty">You have not asked a question yet. Open a coin and ask under Yours.</p>{/if}
    </section>
    {/if}
  {/if}
  <Foot />
{/if}

<style>
  .act { margin-top: 18px; }
  .door { max-width: 640px; margin-top: 28px; }
  .jump { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 22px; }
  .jump .chip span { color: var(--ink-3); font-weight: 500; margin-left: 6px; }
  .sec { scroll-margin-top: 80px; }
  .empty { padding: 16px 0; border-bottom: 1px solid var(--rule); color: var(--ink-2); }
  .rows :global(.ic) { width: 14px; height: 14px; color: var(--ink-3); align-self: center; }
  .rows .st :global(.ic), .rows .k :global(.ic) { color: inherit; width: 15px; height: 15px; }
  .s { font-weight: 700; font-size: 14px; letter-spacing: 0.04em; }
  .chg > a { grid-template-columns: 120px 64px 250px 1fr 16px; }
  .chg .d { color: var(--ink-3); font-size: 14px; }
  .chg .h { font-weight: 600; }
  .chg .t { color: var(--ink-2); }
  .rc > a { grid-template-columns: 170px minmax(0, 1.3fr) minmax(0, 1fr) 170px 16px; align-items: center; }
  .rc .s b { font: 700 15px var(--sans); letter-spacing: 0.04em; display: block; }
  .rc small { display: block; color: var(--ink-3); font: 400 13px var(--sans); letter-spacing: 0; }
  .rc .v { font: 400 17px/1.35 var(--serif); }
  .rc .bar { display: block; height: 6px; background: var(--sunk); border-radius: 3px; margin-top: 6px; max-width: 140px; }
  .rc .bar i { display: block; height: 100%; background: var(--ink); border-radius: 3px; }
  .dv > a { grid-template-columns: 64px 130px 1fr 190px 16px; align-items: center; }
  .dv .d { color: var(--ink-2); }
  .dv .t { font: 400 16px/1.4 var(--serif); }
  .qa > a { grid-template-columns: 64px 1fr 190px 150px 16px; align-items: center; }
  .rr > a { grid-template-columns: 90px 1fr 160px 16px; align-items: center; }
  .rr .n { color: var(--ink-2); }
  .rr .d { color: var(--ink-3); font-size: 14px; }
  .qa .q { font: 400 17px/1.4 var(--serif); }
  .qa .d { color: var(--ink-3); font-size: 14px; }
  .five { display: grid; grid-template-columns: repeat(5, 1fr); margin-top: 28px; border-top: 1px solid var(--ink); border-bottom: 1px solid var(--ink); }
  .five > div { padding: 14px 16px 16px 0; }
  .five > div + div { padding-left: 16px; border-left: 1px solid var(--rule); }
  .five b { display: block; font-weight: 600; }
  .five span { font-size: 13px; color: var(--ink-2); }
  @media (max-width: 860px) {
    .chg > a, .dv > a, .qa > a { grid-template-columns: 56px 1fr 16px; gap: 2px 12px; }
    .rr > a { grid-template-columns: 70px 1fr 16px; gap: 2px 12px; }
    .rr .d { grid-column: 2; }
    .rr > a :global(.ic) { grid-column: 3; grid-row: 1 / 3; }
    .chg .d { grid-column: 1 / -1; grid-row: 1; font-size: 13px; }
    .chg .t, .dv .t, .dv .st, .qa .d, .qa .st { grid-column: 2; }
    .chg > a :global(.ic), .arrow { grid-column: 3; grid-row: 2 / 4; }
    .dv .arrow, .qa .arrow { grid-row: 1 / 4; }
    .rc > a { grid-template-columns: 1fr 16px; gap: 6px 12px; }
    .rc > a > span:not(.arrow) { grid-column: 1; }
    .rc .arrow { grid-column: 2; grid-row: 1 / 5; }
    .five { grid-template-columns: 1fr; }
    .five > div + div { padding-left: 0; border-left: 0; border-top: 1px solid var(--rule); }
  }
</style>
