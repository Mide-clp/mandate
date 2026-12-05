<script lang="ts">
  /*
    Money (Home design language, 11 Oct 2026; wireframe docs/design/wireframes/money.md, "desk" revision). The hero:
    what was spent today against the budget, the plain verdict (on budget or not), what stops the spending, and the one
    call to action. Then the desk, a bento of pop-out cards (PopCard, shared with Home): today's budget, the AI
    services, the last 30 days, where it went, our count against the bills, your portfolio and the ink card on how a
    dollar is counted. Each card says one thing with one figure and a live illustration and opens into a panel with
    the full detail (the meter, the breakdown, the bill check, the positions). Then the stage, spend by day, across
    the width, and the ledger of AI sessions. Every figure is the server's; the screen never adds ledger values.
  */
  import { Screen, TileStrip, Skeleton, Inspector, Empty, Lede, BlockHead, Table, CostTip, PositionList, PopCard, Glyph } from '#lib/components';
  import { reveal } from '#lib/motion/reveal';
  import { mandate } from '#lib/shell/mandate.svelte';
  import SpendGauge from '#lib/components/desk/SpendGauge.svelte';
  import Orbit from '#lib/components/desk/Orbit.svelte';
  import GrowPill from '#lib/screens/settings/controls/GrowPill.svelte';
  import SessionDots from '#lib/screens/money/viz/SessionDots.svelte';
  import ShareBar from '#lib/screens/money/viz/ShareBar.svelte';
  import BillTiles from '#lib/screens/money/viz/BillTiles.svelte';
  import SpendFlow from '#lib/screens/money/viz/SpendFlow.svelte';
  import Banner from '#lib/shell/Banner.svelte';
  import { formatUsd } from '#lib/money';
  import { flashOnChange } from '#lib/motion/flash';
  import { sessions as sessionsDecl, type SessionRow } from '#lib/table/declarations/money';
  import type { LedgerRow, Provider } from '#lib/api';
  import { useMoneyHome, useLedger, useSummary, useReconciliation, useProviders, usePortfolios, useBook, useTrading } from '#lib/screens/money/query';
  import type { Day } from '#lib/screens/money/SpendChart.svelte';
  import MoneyStage, { type Tab } from '#lib/screens/money/MoneyStage.svelte';
  import Breakdown, { type View, type Row } from '#lib/screens/money/Breakdown.svelte';
  import BillCheck from '#lib/screens/money/BillCheck.svelte';
  import Services from '#lib/screens/money/Services.svelte';
  import HowItSpends from '#lib/screens/money/HowItSpends.svelte';
  import EquityCurve from '#lib/screens/money/EquityCurve.svelte';
  import { freshness } from '#lib/shell/freshness.svelte';
  import { today as todayOf, daysAgo, dayRange, short, hhmm } from '#lib/screens/money/days';
  import { service, serviceState, job, modelName, andList, billWord, budgetVerdict, share, TOP_UP } from '#lib/screens/money/words';
  import { dollars, pct, tokens } from '#lib/screens/money/fmt';

  // The windows follow the freshness clock, so a page left open past UTC midnight moves to the new day by itself
  // (each is a day string, so the queries refetch only when the day changes, not every second).
  const to = $derived(todayOf(freshness.now));
  const from30 = $derived(daysAgo(29, freshness.now));
  const from14 = $derived(daysAgo(13, freshness.now));
  const money = useMoneyHome();
  const summary = useSummary(() => from30, () => to);
  const byDay = useLedger(() => 'day', () => from30, () => to);
  const byService = useLedger(() => 'provider', () => from30, () => to);
  const byJob = useLedger(() => 'kind', () => from30, () => to);
  const byModel = useLedger(() => 'provider,model', () => from30, () => to);
  const byDayService = useLedger(() => 'day,provider', () => from30, () => to);
  const byDayJob = useLedger(() => 'day,kind', () => from30, () => to);
  const bySession = useLedger(() => 'day,run,kind,provider,model,subject', () => from30, () => to);
  const recon = useReconciliation(() => from14, () => to);
  const providers = useProviders();
  const portfolios = usePortfolios();
  const bookId = $derived([...(portfolios.data ?? [])].filter((p) => p.open_positions > 0).sort((a, b) => b.open_positions - a.open_positions)[0]?.id ?? null);
  const bookName = $derived(portfolios.data?.find((p) => p.id === bookId)?.name ?? null);
  const book = useBook(() => bookId);
  const trading = useTrading();

  const errorOf = (q: { isError: boolean; error: unknown }, path: string) => (q.isError ? `GET ${path} returned ${(q.error as { status?: number })?.status ?? 'an error'}: ${(q.error as Error)?.message ?? 'no response'}.` : null);
  const moneyError = $derived(errorOf(money, '/api/money/home'));

  // The lede: today's figure, the budget, and the one thing that stops the mandate spending, from the data.
  const out = $derived((providers.data ?? []).filter((p) => serviceState(p).credit));
  const working = $derived((providers.data ?? []).filter((p) => p.usable && !serviceState(p).credit));
  const ledeDetail = $derived.by(() => {
    const m = money.data;
    if (!m || !providers.data) return '';
    if (out.length && working.length === 0) return 'Every AI service is out of credit; top up to resume.';
    if (out.length === 2 && working.length) return `Both ${andList(out.map((p) => service(p.provider)))} are out of credit, so only ${andList(working.map((p) => service(p.provider)))} can work; top up to resume.`;
    if (out.length) return `${andList(out.map((p) => service(p.provider)))} ${out.length > 1 ? 'are' : 'is'} out of credit; top up to resume.`;
    if (m.unpriced_calls_today > 0) return `${m.unpriced_calls_today} calls have no price yet and are not in the total.`;
    if (m.estimated) return 'This is our own count; the AI companies\' bills for today have not arrived yet.';
    if (m.reported_today !== null) return `The AI companies' bills say ${formatUsd(m.reported_today)}, checked ${hhmm(m.checked_at)}.`;
    return 'Nothing has run today yet.';
  });
  const topUp = $derived(out.length && TOP_UP[out[0].provider] ? { label: `Top up ${service(out[0].provider)}`, href: TOP_UP[out[0].provider] } : null);

  const tiles = $derived([
    { label: 'Last 30 days', cost: summary.data?.spent ?? null, sub: summary.data ? `${summary.data.runs} AI sessions` : 'loading' },
    { label: 'Per AI session', cost: summary.data ? summary.data.avg_cost_per_run : null, sub: 'average, last 30 days' },
    { label: "Bills today", cost: money.data?.reported_today ?? null, sub: money.data?.checked_at ? `checked ${hhmm(money.data.checked_at)}` : 'none in yet' },
    { label: 'Daily budget', cost: money.data?.budget_today ?? null, sub: 'resets 00:00 UTC' },
  ]);

  // Spend by day: one slot per UTC day, the server's day totals, nothing summed here.
  const days = $derived.by<Day[]>(() => {
    const m = new Map((byDay.data?.rows ?? []).map((r) => [r.day!, r]));
    return dayRange(from30, to).map((d) => { const r = m.get(d); return { day: d, cost: r ? r.cost_usd : null, calls: r?.calls ?? 0, runs: r?.runs ?? 0, unpriced: r?.unpriced_calls ?? 0 }; });
  });
  const dayTotals = $derived(Object.fromEntries((byDay.data?.rows ?? []).map((r) => [r.day!, r.cost_usd])));
  const spentDays = $derived(days.filter((d) => d.cost !== null).length);
  let selectedDay = $state<string | null>(null);
  let focus = $state(false);
  let stageTab = $state<Tab>('30');
  let stageCursor = $state<string | null>(null);
  $effect(() => { if (focus) window.scrollTo({ top: 0 }); });
  function look(day: string) {
    selectedDay = day; focus = false;
    requestAnimationFrame(() => document.getElementById('ses-h')?.scrollIntoView({ behavior: 'smooth', block: 'start' }));
  }

  let view = $state<View>('service');
  const asRow = (r: LedgerRow, key: string, label: string, detail?: string): Row => ({ key, label, detail, cost: r.cost_usd, calls: r.calls, unpriced: r.unpriced_calls });
  const views = $derived<Record<View, Row[]>>({
    service: (byService.data?.rows ?? []).map((r) => asRow(r, r.provider ?? 'not known', service(r.provider))),
    job: (byJob.data?.rows ?? []).map((r) => asRow(r, r.kind ?? 'not known', job(r.kind))),
    model: (byModel.data?.rows ?? []).map((r) => asRow(r, `${r.provider}:${r.model}`, modelName(r.model), service(r.provider))),
  });

  const tok = (r: LedgerRow) => [tokens(r.tokens.uncached_input) && `${tokens(r.tokens.uncached_input)} in`, tokens(r.tokens.output) && `${tokens(r.tokens.output)} out`].filter(Boolean).join(', ') || 'not known';
  const sessionRows = $derived.by<SessionRow[]>(() => (bySession.data?.rows ?? [])
    .map((r) => ({ key: `${r.run ?? 'none'}:${r.day}:${r.kind}:${r.model}`, day: r.day ?? 'not known', job: job(r.kind), asset: r.subject_name ?? 'No asset', model: `${modelName(r.model)}`, service: service(r.provider), calls: r.calls, tokens: tok(r), cost: r.cost_usd, unpriced: r.unpriced_calls }))
    .sort((a, b) => (a.day === b.day ? Number(b.cost) - Number(a.cost) : a.day < b.day ? 1 : -1)));
  const daySessions = $derived(selectedDay ? sessionRows.filter((r) => r.day === selectedDay) : sessionRows);
  let allSessions = $state(false);
  const shownSessions = $derived(allSessions ? daySessions : daySessions.slice(0, 12));

  const holdings = $derived(book.data?.holdings ?? []);
  const totals = $derived(book.data?.analytics.totals ?? null);
  const providersList = $derived<Provider[]>(providers.data ?? []);
  // The desk cards: one figure and one plain line each; the panels carry the rest.
  const spentN = $derived(Number(money.data?.spent_today ?? 0));
  const budgetN = $derived(Number(money.data?.budget_today ?? 0));
  const verdict = $derived(budgetVerdict(spentN, budgetN));
  const last14 = $derived(days.slice(-14).map((d) => Number(d.cost ?? 0)));
  const svcCards = $derived(providersList.map((p) => ({ name: service(p.provider), ok: p.usable && !serviceState(p).credit })));
  const svcWorking = $derived(svcCards.filter((s) => s.ok).length);
  const svcLine = $derived.by(() => {
    if (!providers.data) return 'Reading the AI services.';
    const off = svcCards.filter((s) => !s.ok).map((s) => s.name);
    if (!off.length) return 'Every AI service is taking jobs.';
    if (off.length === svcCards.length) return `${andList(off)} ${off.length > 1 ? 'are all' : 'is'} out of credit or paused; nothing can run until one is topped up.`;
    return `${andList(off)} ${off.length > 1 ? 'are' : 'is'} out of credit or paused; the rest take the jobs.`;
  });
  let svcOpen = $state(false);
  const monthLine = $derived(summary.data ? `${summary.data.runs} AI sessions, about ${summary.data.avg_cost_per_run ? formatUsd(summary.data.avg_cost_per_run) : 'not known'} each. One dot per session, one column per day.` : '');
  const whereParts = $derived(views.service.map((r) => ({ label: r.label, value: Number(r.cost) })));
  const whereTop = $derived.by(() => {
    const s = [...whereParts].sort((a, b) => b.value - a.value);
    const total = s.reduce((n, p) => n + p.value, 0);
    return s.length && total > 0 ? { label: s[0].label, share: share(s[0].value / total), rest: s.slice(1).map((p) => p.label) } : null;
  });
  const whereLine = $derived(whereTop ? `of the last 30 days went to ${whereTop.label}${whereTop.rest.length ? `; ${andList(whereTop.rest)} took the rest` : ''}.` : 'Nothing was spent in the last 30 days.');
  const billRows = $derived(recon.data?.rows ?? []);
  const billTones = $derived([...billRows].reverse().map((r) => billWord(r, formatUsd).tone));
  const billMatched = $derived(billRows.filter((r) => billWord(r, formatUsd).tone === 'success').length);
  const billOff = $derived(billRows.filter((r) => billWord(r, formatUsd).word.startsWith('Differs')).length);
  const billLine = $derived(!billRows.length ? 'No AI calls in 14 days, so nothing to check.' : billOff ? `${billOff} ${billOff === 1 ? 'check differs' : 'checks differ'} from the AI companies' bills; open it to see why.` : `checks match the AI companies' own bills in 14 days; none differs. The rest have no bill to compare yet.`);
  const bookLine = $derived(totals ? `Worth ${dollars(totals.value)} against ${dollars(totals.invested)} put in.${bookName ? ` ${bookName} portfolio.` : ''}` : portfolios.data && !bookId ? 'No open positions yet.' : 'Reading your portfolio.');
  const spentPct = $derived(money.data?.budget_today && Number(money.data.budget_today) > 0 ? Math.min(1, Number(money.data.spent_today) / Number(money.data.budget_today)) : 0);
</script>

<Screen views id="money" title="Money">
  {#snippet decision()}
    {#if moneyError && !money.data}
      <Banner kind="unavailable" heading="Mandate is not answering." text={moneyError} action={{ label: 'Retry', onclick: () => money.refetch() }} />
    {:else}
      {#snippet stage()}
        <BlockHead id="day-h" label="Spend by day" meta={`our count, ${spentDays} of 30 UTC days with spend`} />
        {#if byDay.isError}
          <Banner kind="unavailable" heading="Spend by day is not answering." text={errorOf(byDay, '/api/money/ledger') ?? ''} action={{ label: 'Retry', onclick: () => byDay.refetch() }} />
        {:else if byDay.data && money.data}
          <MoneyStage {days} dayService={byDayService.data?.rows ?? []} dayJob={byDayJob.data?.rows ?? []} services={byService.data?.rows ?? []}
            recon={recon.data?.rows ?? []} providers={providersList} budget={money.data.budget_today} bind:selected={selectedDay} bind:focus bind:tab={stageTab} bind:cursor={stageCursor} onlook={look} />
        {:else}
          <div class="reserve"><Skeleton lines={4} /></div>
        {/if}
      {/snippet}
      <div class="stack" data-focus={focus ? 'true' : undefined}>
      {#if focus}<section class="focus-stage" aria-labelledby="day-h">{@render stage()}</section>{/if}
      <div class="rest" inert={focus}>
        <div class="hero">
          <div class="lead">
            {#if money.data}
              <Lede kicker="Spent today" figure={formatUsd(money.data.spent_today)} head={`spent today of ${money.data.budget_today ? formatUsd(money.data.budget_today) : 'no'} budget.`} detail={ledeDetail} />
            {:else}
              <Skeleton lines={2} />
            {/if}
          </div>
          <aside class="act" aria-label="Today's verdict">
            <p class="t-label muted">Is it on budget?</p>
            {#if money.data}
              <p class="verdict" data-tone={verdict.tone} data-verdict><Glyph name={verdict.tone === 'success' ? 'check' : verdict.tone === 'danger' ? 'octagon-alert' : 'triangle-alert'} /><span>{verdict.word}</span></p>
              <p class="t-secondary muted vline">{verdict.line}</p>
              <div class="meter" role="meter" aria-label="Daily budget used" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(spentPct * 100)} aria-valuetext={`${formatUsd(money.data.spent_today)} of ${formatUsd(money.data.budget_today)}`}>
                <i style:transform="scaleX({Math.max(spentPct, 0.006)})"></i><b style:left="50%"></b><b style:left="80%"></b>
              </div>
            {:else}<Skeleton lines={2} />{/if}
            <div class="cta">
              {#if topUp}<GrowPill label={topUp.label} href={topUp.href} external />{/if}
              <a class="link t-secondary" href="/research/platform/settings#daily-budget">Change the daily budget in Settings</a>
            </div>
          </aside>
        </div>

        <section class="desk-wrap" aria-labelledby="desk-h">
          <BlockHead id="desk-h" label="The money desk" meta="Open any card for the full picture" />
          <div class="desk">
            <PopCard id="today" i={0} span={2} kicker="Today's budget" title="Today's spending against the budget" line={`${verdict.line} The columns are the last 14 days.`}>
              {#snippet figure()}{money.data ? formatUsd(money.data.spent_today) : 'not known'}<small class="unit">&nbsp;of {money.data?.budget_today ? formatUsd(money.data.budget_today) : 'no budget'}</small>{/snippet}
              {#snippet viz()}<SpendGauge spent={spentN} budget={budgetN} days={last14} />{/snippet}
              {#snippet detail()}
                {#if money.data}
                  <div class="budget">
                    <p class="t-body spent"><span use:flashOnChange={money.data.spent_today}><CostTip cost={{ cost_usd: money.data.spent_today, unpriced_calls: money.data.unpriced_calls_today, scope: `UTC day ${to}` }} type="t-body" /></span> spent of {money.data.budget_today ? formatUsd(money.data.budget_today) : 'no budget'}. {verdict.line}</p>
                    <p class="t-secondary muted">When it is spent, AI work waits until 00:00 UTC. Big jobs stop earlier: a deep job needs half the day left, a standard one a fifth.</p>
                  </div>
                {/if}
                <div class="gap"><TileStrip {tiles} ruled /></div>
                <p class="t-secondary note"><a class="link" href="/research/platform/settings#daily-budget">Open Settings</a> to change the daily budget.</p>
              {/snippet}
            </PopCard>
            <PopCard id="services" i={1} kicker="AI services" title="Which AI services can take jobs now" line={svcLine} bind:open={svcOpen}>
              {#snippet figure()}{#if providers.data}<span class:down={svcWorking === 0}>{svcWorking} of {svcCards.length}</span><small class="unit">&nbsp;working</small>{:else}n/a{/if}{/snippet}
              {#snippet viz()}<Orbit services={svcCards} running={mandate.running} />{/snippet}
              {#snippet detail()}
                {#if providers.data}<Services providers={providersList} />{:else if providers.isError}<p class="t-secondary muted note">AI service states are not answering.</p>{:else}<Skeleton lines={3} />{/if}
                <p class="t-secondary note">A service out of credit is skipped; its jobs go to the next AI in each job's order, set in <a class="link" href="/research/platform/settings#policy">Settings</a>.</p>
              {/snippet}
            </PopCard>
            <PopCard id="month" i={2} kicker="Last 30 days" title="The last 30 days in figures" line={monthLine}>
              {#snippet figure()}{summary.data ? formatUsd(summary.data.spent) : 'not known'}{/snippet}
              {#snippet viz()}<SessionDots runs={days.map((d) => d.runs)} />{/snippet}
              {#snippet detail()}<TileStrip {tiles} ruled /><p class="t-secondary note">Our count, by UTC day, the day the AI companies bill on.</p>{/snippet}
            </PopCard>
            <PopCard id="where" i={3} kicker="Where it went" title="Where the money went" line={whereLine}>
              {#snippet figure()}{whereTop ? whereTop.share : 'not known'}{/snippet}
              {#snippet viz()}<ShareBar parts={whereParts} />{/snippet}
              {#snippet detail()}
                {#if byService.data && byJob.data && byModel.data}
                  <Breakdown {views} bind:view period={`${short(from30)} to ${short(to)}`} />
                {:else if byService.isError}
                  <Banner kind="unavailable" heading="The breakdown is not answering." text={errorOf(byService, '/api/money/ledger') ?? ''} action={{ label: 'Retry', onclick: () => byService.refetch() }} />
                {:else}<Skeleton lines={3} />{/if}
              {/snippet}
            </PopCard>
            <PopCard id="bills" i={4} kicker="Against the bills" title="Our count against the AI companies' bills" line={billLine}>
              {#snippet figure()}{#if recon.data}{billMatched}<small class="unit">&nbsp;of {billRows.length} match</small>{:else}n/a{/if}{/snippet}
              {#snippet viz()}<BillTiles tones={billTones} />{/snippet}
              {#snippet detail()}
                {#if recon.data}
                  <BillCheck rows={recon.data.rows} {dayTotals} stale={recon.data.last_failure} />
                {:else if recon.isError}
                  <Banner kind="unavailable" heading="The bill check is not answering." text={errorOf(recon, '/api/money/reconciliation') ?? ''} action={{ label: 'Retry', onclick: () => recon.refetch() }} />
                {:else}<Skeleton lines={3} />{/if}
                <p class="t-secondary note">{money.data?.checked_at ? `Bills checked ${hhmm(money.data.checked_at)}.` : ''} Our count is our own sum of every AI call; a bill is what the company says it charged.</p>
              {/snippet}
            </PopCard>
            <PopCard id="book" i={5} kicker="Your portfolio" title="Your portfolio" line={bookLine}>
              {#snippet figure()}{#if totals}<span class:up={totals.unrealized_pnl >= 0} class:down={totals.unrealized_pnl < 0}>{pct(totals.pnl_percent)}</span>{:else}None open{/if}{/snippet}
              {#snippet viz()}{#if book.data}<EquityCurve points={book.data.history} height={64} />{/if}{/snippet}
              {#snippet detail()}
                {#if book.data && totals}
                  <div class="book">
                    <p class="value"><span class="t-tile" use:flashOnChange={Math.round(totals.value)}>{dollars(totals.value)}</span>
                      <span class="t-data chg" class:up={totals.unrealized_pnl >= 0} class:down={totals.unrealized_pnl < 0}>{dollars(totals.unrealized_pnl, true)} ({pct(totals.pnl_percent)})</span></p>
                    <p class="t-secondary muted">{dollars(totals.invested)} put in. Sold positions earned {dollars(totals.realized_pnl, true)} more. Prices every 30 min.</p>
                    <EquityCurve points={book.data.history} height={140} />
                    <PositionList positions={holdings} status="success" limit={20} />
                    <p class="t-secondary muted note"><a class="link" href="/research/admin/portfolio">Open the Portfolio</a> for every book, its exit plans and its log.</p>
                  </div>
                {:else if portfolios.data && !bookId}
                  <p class="t-secondary muted note">No open positions. An asset you mark ready to buy opens one in the <a class="link" href="/research/admin/portfolio">Portfolio</a>.</p>
                {:else if book.isError || portfolios.isError}
                  <p class="t-secondary muted note">The portfolio is not answering.</p>
                {:else}<Skeleton lines={4} />{/if}
                {#if trading.data}
                  <p class="t-secondary muted note">Paper trader: {trading.data.days.length ? `${trading.data.today_sol} SOL today` : 'no trades yet'}. Practice mode, daily loss limit {trading.data.daily_loss_cap_sol} SOL.</p>
                {/if}
              {/snippet}
            </PopCard>
            <PopCard id="how" i={6} span={2} tone="ink" kicker="How the desk spends" title="How a dollar is counted" line="Every AI call is priced the moment it runs, added up by UTC day, checked against the AI companies' bills, and stopped at the daily budget.">
              {#snippet figure()}4 steps{/snippet}
              {#snippet viz()}<SpendFlow live={!mandate.paused} capped={budgetN > 0 && spentN >= budgetN} cap={money.data?.budget_today ? formatUsd(money.data.budget_today) : 'the budget'} />{/snippet}
              {#snippet detail()}<HowItSpends {topUp} budget={money.data?.budget_today ? formatUsd(money.data.budget_today) : 'the budget'} />{/snippet}
            </PopCard>
          </div>
        </section>

        <section aria-labelledby="day-h" class="daysec" {@attach reveal(0)}>
          {#if !focus}{@render stage()}{:else}<BlockHead id="day-h" label="Spend by day" meta="in focus above" />{/if}
        </section>
      </div>
      </div>
    {/if}
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    <div class="list-wrap" inert={focus} data-focus={focus ? 'true' : undefined}>
      <section aria-labelledby="ses-h" class="sessions" {@attach reveal(0)}>
        <BlockHead id="ses-h" label="Every AI session" meta={selectedDay ? `${short(selectedDay)} only` : `last 30 UTC days, ${sessionRows.length} sessions`} />
        {#if selectedDay}<p class="t-secondary showing">Showing {short(selectedDay)}. <button type="button" class="link clear" onclick={() => (selectedDay = null)}>Clear</button></p>{/if}
        {#if bySession.isError}
          <Banner kind="unavailable" heading="The AI sessions are not answering." text={errorOf(bySession, '/api/money/ledger') ?? ''} action={{ label: 'Retry', onclick: () => bySession.refetch() }} />
        {:else}
          <Table decl={sessionsDecl} rows={shownSessions} state={{ loading: bySession.isPending }}>
            {#snippet cell({ row, col })}
              {#if col.id === 'cost'}<CostTip cost={{ cost_usd: row.cost, calls: row.calls, unpriced_calls: row.unpriced, scope: `UTC day ${row.day}` }} unpriced="no price yet" />
              {:else if col.id === 'model'}<span class="t-secondary">{row.model}</span>
              {:else if col.id === 'tokens'}<span class="t-data muted">{row.tokens}</span>
              {:else if col.id === 'day'}<span class="t-data">{row.day}</span>
              {:else if col.id === 'calls'}<span class="t-data">{row.calls}</span>
              {:else if col.id === 'asset'}<span class="t-secondary" class:muted={row.asset === 'No asset'}>{row.asset}</span>
              {:else}<span class="name">{row.job}</span>{/if}
            {/snippet}
            {#snippet empty()}
              <Empty status="success" count={0} type="no-results" screen="money.sessions" heading="No AI sessions in this period." line={`Nothing ran between ${short(from30)} and ${short(to)}.`} />
            {/snippet}
          </Table>
          {#if daySessions.length > 12}
            <p class="t-secondary more"><button type="button" class="link clear" aria-expanded={allSessions} onclick={() => (allSessions = !allSessions)}>{allSessions ? 'Show the 12 newest' : `Show all ${daySessions.length} sessions`}</button></p>
          {/if}
        {/if}
      </section>

    {#if money.data && sessionRows.length === 0 && bySession.data && spentDays === 0}
      <Empty status="success" count={0} type="first-use" screen="money.days" heading="No spend yet." line="The first AI call shows here with its price; the daily budget is set in Settings." link={{ label: 'Open Settings', href: '/research/platform/settings#daily-budget' }} />
    {/if}
    </div>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Day" />{/snippet}
</Screen>

<style>
  .stack, .rest { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-12); }
  .rest { transition: opacity var(--motion-enter) var(--ease-enter), translate var(--motion-enter) var(--ease-enter); }
  .stack[data-focus="true"] .rest { opacity: 0.16; translate: 0 24px; pointer-events: none; }
  .focus-stage { display: grid; }
  .muted { color: var(--fg-muted); }
  .note { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .reserve { min-height: 208px; padding-top: var(--size-6); }

  /* The hero: the lede on the left, the verdict and the one action on the right, both opening on the 2 px rule. */
  .hero { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-6); }
  .lead { display: grid; }
  .act { display: grid; align-content: start; gap: var(--size-2); }
  .act p { margin: 0; }
  .verdict { display: inline-flex; align-items: center; gap: var(--size-2); font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); font-weight: 500; }
  .verdict[data-tone="success"] { color: var(--fg-success); }
  .verdict[data-tone="warning"] { color: var(--fg-warning); }
  .verdict[data-tone="danger"] { color: var(--fg-danger); }
  .vline { max-width: 40ch; }
  .meter { position: relative; height: 8px; margin-top: var(--size-2); background: var(--budget-track); border-radius: var(--radius-pill); }
  .meter i { position: absolute; inset: 0; background: var(--fg); transform-origin: left; border-radius: inherit; }
  .meter b { position: absolute; top: -4px; width: 1px; height: 16px; background: var(--fg-muted); }
  .cta { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3) var(--size-5); margin-top: var(--size-4); }
  @media (width >= 1024px) {
    .hero { grid-template-columns: minmax(0, 8fr) minmax(0, 4fr); column-gap: var(--size-12); }
    .act { border-top: 2px solid var(--fg); padding-top: var(--size-3); }
  }
  @media (prefers-reduced-motion: no-preference) {
    .meter i { animation: money-meter-fill 900ms 300ms var(--ease-studio) both; }
  }
  @keyframes -global-money-meter-fill { from { scale: 0 1; } }

  /* The desk: three columns on a desk, two on a tablet (the ink card keeps the full row), one in the hand. */
  .desk { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-5); margin-top: var(--size-4); }
  @media (width < 1024px) { .desk { grid-template-columns: repeat(2, minmax(0, 1fr)); } .desk :global(.cell) { grid-column: auto; } .desk :global(.cell[data-tone="ink"]) { grid-column: 1 / -1; } }
  @media (width < 640px) { .desk { grid-template-columns: minmax(0, 1fr); } }
  /* In the hand the stage comes straight after the hero, so the day and its story are one thumb away. */
  @media (width < 1024px) { .daysec { order: 1; } .desk-wrap { order: 2; } }
  .unit { margin-left: 0.25em; font-size: var(--text-h2); letter-spacing: 0; color: var(--fg-muted); font-weight: 400; }
  .up, .chg.up { color: var(--fg-success); }
  .down, .chg.down { color: var(--fg-danger); }
  .gap { margin: var(--size-4) 0; }
  .budget, .book { display: grid; gap: var(--size-2); }
  .budget p, .book p { margin: 0; }
  .value { display: flex; align-items: baseline; flex-wrap: wrap; gap: var(--size-3); }

  /* Sections below the desk rise into place as they scroll in, like the cards. */
  @media (prefers-reduced-motion: no-preference) {
    .daysec:global([data-reveal="wait"]), .sessions:global([data-reveal="wait"]) { opacity: 0; }
    .daysec:global([data-reveal="in"]), .sessions:global([data-reveal="in"]) { animation: money-rise 560ms var(--ease-studio) both; }
  }
  @keyframes -global-money-rise { from { opacity: 0; transform: perspective(1200px) translateY(32px) rotateX(6deg); } }

  .sessions { display: grid; }
  .list-wrap { display: grid; gap: var(--size-8); transition: opacity var(--motion-enter) var(--ease-enter); }
  .list-wrap[data-focus="true"] { opacity: 0.16; pointer-events: none; }
  .showing { margin: var(--size-2) 0 0; }
  .clear { background: none; border: 0; padding: 0; font: inherit; color: inherit; cursor: pointer; }
  .name { font-weight: 500; }
  .more { margin: var(--size-3) 0 0; }
</style>
