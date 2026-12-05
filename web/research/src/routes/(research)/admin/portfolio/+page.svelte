<script lang="ts">
  import { onDestroy, tick } from 'svelte';
  import { page } from '$app/state';
  /*
    Portfolio (migrate/portfolio, 11 Oct 2026; wireframe docs/design/wireframes/portfolio.md). The paper book, moved
    from the old telegram_listener page into the console. Masthead from Screen, then: the book pills and the paper
    stamp; the lede (worth, the gain on paper against what went in, what selling banked); the value stage (the curve
    you scrub, its window tabs, class lens, rail and day detail); where the gain came from (on paper against banked,
    the split bar and three cards); the positions as cards, each opening its file in the Inspector (log, thesis, exit
    plan) with the add-a-position form above them; and every change in the shared table. Every figure is the
    server's. Paper trading: no real money moves, and the page says so where a change is made.
    One locked thesis per trade (15 Oct 2026): each card shows the thesis its position locked; a broken one puts Close
    position under the card, which opens the file's change form prefilled with the whole quantity at the price now and
    its confirm open, for the operator to confirm. ?position=<subject id> (the exit prompt's link) opens that file on
    its Thesis tab. Nothing closes on its own.
    Research from the book (14 Oct 2026): under each card its thesis chip, where its research stands, Research this and
    Build or Rebuild thesis (PositionActions), each asking first through BookResearch's confirms; the positions head
    offers Research all positions and Refresh all theses with the total and a row per position, and links the Daily
    portfolio review.
  */
  import { useQueryClient, createQuery } from '@tanstack/svelte-query';
  import { toast } from 'svelte-sonner';
  import { getKnobs } from '#lib/api/settings';
  import { Screen, Inspector, Empty, Lede, BlockHead, Table, Skeleton, Button } from '#lib/components';
  import Glyph from '#lib/components/Glyph.svelte';
  import Banner from '#lib/shell/Banner.svelte';
  import { keys } from '#lib/query/keys';
  import { getPriceStatus, type PortfolioHolding } from '#lib/api';
  import { changes as changesDecl, type LogRow } from '#lib/table/declarations/portfolio';
  import { usePortfolios, useHoldings, useAnalytics, useHistory, useLog, usePriceStatus, useRefreshPrices, useCreatePortfolio, useUndoEntry, useBookUndo } from '#lib/screens/portfolio/query';
  import { offerUndo } from '#lib/screens/portfolio/undo';
  import ValueStage from '#lib/screens/portfolio/ValueStage.svelte';
  import GainStory from '#lib/screens/portfolio/GainStory.svelte';
  import PositionCard from '#lib/screens/portfolio/PositionCard.svelte';
  import PositionFile, { type FileTab } from '#lib/screens/portfolio/PositionFile.svelte';
  import ChangeForm from '#lib/screens/portfolio/ChangeForm.svelte';
  import BookTabs from '#lib/screens/portfolio/BookTabs.svelte';
  import { dollars, pct, change, day, clock } from '#lib/screens/portfolio/words';
  import { usePositionsResearch } from '#lib/screens/portfolio/query';
  import PositionActions from '#lib/screens/portfolio/PositionActions.svelte';
  import AddressRow from '#lib/components/AddressRow.svelte';
  import BookResearch from '#lib/screens/portfolio/BookResearch.svelte';
  import type { PositionRow } from '#lib/screens/portfolio/review-api';

  const qc = useQueryClient();
  const books = usePortfolios();
  let chosen = $state<string | null>(null);
  try { chosen = localStorage.getItem('mandate.portfolio.book'); } catch { /* private window */ }
  // Settings, "Default portfolio": the book named there opens when this browser has not picked one yet.
  const knobsQ = createQuery(() => ({ queryKey: keys.settings.one('knobs'), queryFn: getKnobs, staleTime: 60_000, retry: false }));
  const preferred = $derived(String(knobsQ.data?.sections.find((x) => x.id === 'portfolio')?.knobs.find((k) => k.key === 'default_portfolio')?.value ?? '').trim().toLowerCase());
  const pid = $derived.by(() => {
    const bookList = books.data ?? [];
    if (chosen && bookList.some((b) => b.id === chosen)) return chosen;
    const named = preferred ? bookList.find((b) => b.name.trim().toLowerCase() === preferred) : undefined;
    if (named) return named.id;
    return [...bookList].sort((a, b) => b.open_positions - a.open_positions)[0]?.id ?? null;
  });
  $effect(() => { if (pid) try { localStorage.setItem('mandate.portfolio.book', pid); } catch { /* ignore */ } });
  const book = $derived(books.data?.find((b) => b.id === pid) ?? null);

  const holdings = useHoldings(() => pid);
  const analytics = useAnalytics(() => pid);
  let lens = $state('ALL');
  let stageView = $state<'total' | 'asset'>('total');
  const history = useHistory(() => pid, () => lens);
  const log = useLog(() => pid);
  const status = usePriceStatus();
  const refresh = useRefreshPrices();
  const create = useCreatePortfolio();
  const undo = useUndoEntry();
  const putBack = useBookUndo();

  const held = $derived<PortfolioHolding[]>(holdings.data ?? []);
  // Research and theses from the book: each position's row, read every minute; the confirms live in BookResearch.
  const research = usePositionsResearch(() => pid);
  const rowOf = (sid: string): PositionRow | null => research.data?.positions.find((r) => r.subject_id === sid) ?? null;
  let book$ = $state<BookResearch>();
  let asking = $state<{ sid: string | null; what: 'research' | 'thesis' | null }>({ sid: null, what: null });
  const researchAllWhy = $derived(!research.data ? 'Reading where each position stands.' : research.data.research.count ? undefined : (research.data.research_block || 'Every position has a deep dive on its way or cannot be researched.'));
  const thesesAllWhy = $derived(!research.data ? 'Reading where each position stands.' : research.data.theses.count ? undefined : (research.data.thesis_block || 'Every thesis is building, waiting for you, or has nothing to build.'));
  const totals = $derived(analytics.data?.totals ?? null);
  const lenses = $derived([...new Set(held.map((h) => h.asset_type))].filter((k) => k === 'crypto' || k === 'stock' || k === 'fx'));
  const errorOf = (q: { isError: boolean; error: unknown }, path: string) => (q.isError ? `GET ${path} returned ${(q.error as { status?: number })?.status ?? 'an error'}: ${(q.error as Error)?.message ?? 'no response'}.` : null);

  const ledeHead = $derived(totals ? `${totals.unrealized_pnl >= 0 ? 'up' : 'down'} ${dollars(Math.abs(totals.unrealized_pnl))} (${pct(totals.pnl_percent)}) on ${dollars(totals.invested)} put in.` : '');
  const lastPriced = $derived(status.data?.lastRefresh ? clock(status.data.lastRefresh) : null);
  const ledeDetail = $derived(totals ? `Selling has banked ${dollars(totals.realized_pnl, true)} more. Paper money only; prices refresh every 30 minutes${lastPriced ? `, last at ${lastPriced}` : ''}.` : '');

  // Focus mode lives in the stage; the page steps aside around it.
  let focus = $state(false);
  $effect(() => { if (focus) document.getElementById('pf-value-h')?.scrollIntoView({ block: 'start' }); });

  // Refresh prices: a nudge to the 30 minute job; wait for it, then let every figure settle.
  let refreshNote = $state('');
  let refreshing = $state(false);
  // The wait for the refresh polls every 3 s for up to 2 min; leaving the page aborts it (no poll outlives the page).
  let poll: AbortController | null = null;
  onDestroy(() => poll?.abort());
  const pause = (ms: number, signal: AbortSignal) => new Promise<void>((res, rej) => {
    const t = setTimeout(res, ms);
    signal.addEventListener('abort', () => { clearTimeout(t); rej(new DOMException('Left the page', 'AbortError')); }, { once: true });
  });
  async function refreshPrices() {
    if (refreshing) return;
    refreshing = true; refreshNote = 'Fetching every price now...';
    poll?.abort();
    const ctl = (poll = new AbortController());
    try {
      const r = await refresh.mutateAsync(undefined);
      if (r?.cached) { const s = status.data?.secondsUntilNext; refreshNote = `Prices were refreshed a moment ago${s ? `; try again in ${s} s` : ''}.`; return; }
      const t0 = Date.now();
      while (Date.now() - t0 < 120_000) {
        await pause(3000, ctl.signal);
        const s = await getPriceStatus().catch(() => null);
        if (ctl.signal.aborted) return;
        if (s && !s.isRefreshing) { qc.setQueryData(keys.portfolio.one('prices-status'), s); const n = s.lastRefreshResult; refreshNote = n ? `Prices refreshed: ${n.updated} of ${n.requested} re-priced.` : 'Prices refreshed.'; break; }
      }
      await qc.invalidateQueries({ queryKey: keys.portfolio.all() });
    } catch (e) { if (ctl.signal.aborted) return; refreshNote = `Could not refresh prices: ${(e as Error).message}.`; }
    finally { if (poll === ctl) poll = null; refreshing = false; }
  }

  // The position file in the Inspector.
  let openId = $state<string | null>(null);
  let fileTab = $state<FileTab>('log');
  const opened = $derived(held.find((h) => h.subject_id === openId) ?? null);
  const inspOpen = $derived(!!opened);
  function openFile(h: PortfolioHolding, tab: FileTab = 'log') { openId = h.subject_id; fileTab = tab; }
  // Close position on a broken trade: the file's close flow (prefilled; the operator confirms).
  let file$ = $state<PositionFile>();
  async function closeFlow(h: PortfolioHolding) { openFile(h, 'log'); await tick(); await file$?.close(h.qty, h.current_price); }
  // The exit prompt links here with ?position=<subject id>: open that file on its Thesis tab once the cards are in.
  let linked = false;
  $effect(() => {
    const want = page.url.searchParams.get('position');
    if (linked || !want || !held.length) return;
    const h = held.find((x) => x.subject_id === want);
    if (h) { linked = true; openFile(h, 'thesis'); }
  });

  let adding = $state(false);

  // Every change: each log row carries its ticker from the core.
  const rows = $derived<LogRow[]>((log.data ?? []).map((l) => ({
    key: String(l.id), id: l.id, subject: l.subject_id, ticker: l.ticker || 'Unknown asset', when: l.ts.slice(0, 10), day: day(l.ts),
    change: change(l.qty_delta, l.price_used), delta: l.qty_delta, value: Math.abs(l.value_delta ?? 0), signed: `${l.qty_delta < 0 ? '-' : '+'}${dollars(Math.abs(l.value_delta ?? 0))}`, note: l.note, locked: l.source === 'migrated',
  })));
  let showAll = $state(false);
  const shownRows = $derived(showAll ? rows : rows.slice(0, 30));
  // Undo a line: struck at once; the toast's Undo puts it back while the core keeps it (no dialog).
  async function strike(r: LogRow) {
    try {
      const t = await undo.mutateAsync(r.id);
      offerUndo(`Struck ${r.ticker} ${r.change} from the log.`, t, (tok) => putBack.mutateAsync(tok), `Undone. The ${r.ticker} line is back.`);
    } catch (e) { toast(`Could not strike the line: ${(e as Error).message}.`); }
  }
  function onaction(action: string, rs: LogRow[]) {
    const r = rs[0];
    if (!r) return;
    if (action === 'undo') { strike(r); return; }
    const h = held.find((x) => x.subject_id === r.subject);
    if (h) openFile(h, 'log');
  }
</script>

<Screen id="portfolio" views title="Portfolio">
  {#snippet decision()}
    {#if books.isError && !books.data}
      <Banner kind="unavailable" heading="The portfolio is not answering." text={errorOf(books, '/api/portfolio/portfolios') ?? ''} action={{ label: 'Retry', onclick: () => books.refetch() }} />
    {:else if books.data && !books.data.length}
      <Empty status="success" count={0} type="first-use" screen="portfolio.books" replacesHeading heading="No paper book yet." line="Start one with New book, then add what you hold; prices are fetched for you. No real money moves." />
      <BookTabs books={[]} oncreate={async (n) => (await create.mutateAsync(n)).id} />
    {:else}
      <div class="page" data-focus={focus ? 'true' : undefined}>
        <div class="rest top" inert={focus}>
          <div class="books-row">
            {#if books.data}<BookTabs books={books.data} bind:value={chosen} oncreate={async (n) => (await create.mutateAsync(n)).id} />{:else}<Skeleton lines={1} />{/if}
            <span class="paper t-label" data-paper><Glyph name="info" />Paper money · no real money moves</span>
          </div>
          {#if totals && book}
            <Lede kicker={`${book.name} book · worth now`} figure={dollars(totals.value)} head={ledeHead} detail={ledeDetail} />
          {:else if analytics.isError}
            <Banner kind="unavailable" heading="The book's totals are not answering." text={errorOf(analytics, '/api/portfolio/analytics') ?? ''} action={{ label: 'Retry', onclick: () => analytics.refetch() }} />
          {:else}<Skeleton lines={2} />{/if}
        </div>

        <section aria-labelledby="pf-value-h" class="stage-sec">
          <BlockHead id="pf-value-h" label="The book's value" meta={lastPriced ? `paper, priced ${lastPriced}` : 'paper, priced every 30 min'} />
          {#if history.data}
            <ValueStage days={history.data} bind:lens {lenses} order={held.map((h) => h.subject_id)} bind:view={stageView} bind:focus {refreshing} {refreshNote} onrefresh={refreshPrices} />
          {:else if history.isError}
            <Banner kind="unavailable" heading="The value history is not answering." text={errorOf(history, '/api/portfolio/history') ?? ''} action={{ label: 'Retry', onclick: () => history.refetch() }} />
          {:else}<div class="reserve"><Skeleton lines={4} /></div>{/if}
        </section>

        <div class="rest" inert={focus}>
          <section aria-labelledby="pf-gain-h">
            <BlockHead id="pf-gain-h" label="Where the gain came from" meta="on paper moves with prices; banked is locked in" />
            {#if analytics.data}<GainStory a={analytics.data} holdings={held} />{:else}<Skeleton lines={3} />{/if}
          </section>

          <section aria-labelledby="pf-pos-h" class="positions">
            <BlockHead id="pf-pos-h" label="Positions" meta={held.length ? `${held.length} open · a card opens its log, thesis and exit plan` : 'none open'} />
            <div class="add">
              <Button variant={adding ? 'neutral' : 'primary'} size="md" glyph={adding ? 'x' : 'plus'} aria-expanded={adding} aria-controls="pf-add" onclick={() => (adding = !adding)}>{adding ? 'Close the form' : 'Add a position'}</Button>
              <span class="t-secondary muted">Type a ticker and how many you hold; the price is fetched for you.</span>
            </div>
            {#if held.length && pid}
              <div class="book-acts" data-book-actions>
                <!-- operator, 29 Oct 2026: "why are there no button to refresh price in portfolio"; the stage rail's icon was easy to miss -->
                <Button variant="neutral" size="sm" glyph="rotate-cw" data-book-act="refresh-prices" pending={refreshing} pendingLabel="Refreshing prices..."
                  onclick={refreshPrices}>Refresh prices</Button>
                <Button variant="neutral" size="sm" glyph="scan-search" data-book-act="research" aria-haspopup="dialog" unavailable={researchAllWhy} onclick={() => book$?.askBatch('research')}>Research all positions</Button>
                <Button variant="neutral" size="sm" glyph="file-text" data-book-act="theses" aria-haspopup="dialog" unavailable={thesesAllWhy} onclick={() => book$?.askBatch('theses')}>Refresh all theses</Button>
                <a class="t-secondary review-link" href="/research/admin/portfolio/review" data-review-link>Daily portfolio review</a>
              </div>
              {#if refreshNote}<p class="t-caption muted" data-refresh-note>{refreshNote}</p>{/if}
            {/if}
            {#if adding && pid}
              <div class="add-panel" id="pf-add"><ChangeForm {pid} holding={null} holdings={held} ondone={() => (adding = false)} /></div>
            {/if}
            {#if holdings.isPending}<Skeleton lines={4} />
            {:else if holdings.isError}
              <Banner kind="unavailable" heading="The positions are not answering." text={errorOf(holdings, '/api/portfolio/holdings') ?? ''} action={{ label: 'Retry', onclick: () => holdings.refetch() }} />
            {:else if held.length}
              <div class="grid">
                {#each held as h, i (h.subject_id)}
                  <PositionCard {h} {i} selected={openId === h.subject_id} onopen={(x) => openFile(x)}>
                    {#snippet footer()}
                      {#if h.place?.address}<AddressRow place={h.place} name={h.ticker} inset />{/if}
                      {#if h.trade_thesis?.state === 'broken'}
                        <div class="exit-act" data-card-exit={h.ticker}>
                          <Button variant="destructive-solid" size="md" glyph="x" data-close-position={h.ticker} onclick={() => closeFlow(h)}>Close position</Button>
                          <span class="t-caption">The trade thesis broke; you confirm the close.</span>
                        </div>
                      {/if}
                      <PositionActions compact row={rowOf(h.subject_id)} ticker={h.ticker} subjectId={h.subject_id} asking={asking.sid === h.subject_id ? asking.what : null}
                        onresearch={(r) => book$?.askResearch(r)} onthesis={(r) => book$?.askThesis(r)} />
                    {/snippet}
                  </PositionCard>
                {/each}
              </div>
            {:else}
              <Empty status="success" count={0} type="first-use" screen="portfolio.positions" heading="Nothing open in this book." line="Add a position above: a ticker and how many you hold. Sold positions still count in Banked." />
            {/if}
          </section>
        </div>
      </div>
    {/if}
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    <div class="list-wrap" inert={focus} data-focus={focus ? 'true' : undefined}>
      <section aria-labelledby="pf-log-all-h">
        <BlockHead id="pf-log-all-h" label="Every change" meta={rows.length ? `${rows.length} lines in this book, newest first` : 'the book log'} />
        {#if log.isError}
          <Banner kind="unavailable" heading="The book log is not answering." text={errorOf(log, '/api/portfolio/log') ?? ''} action={{ label: 'Retry', onclick: () => log.refetch() }} />
        {:else}
          <Table decl={changesDecl} rows={shownRows} state={{ loading: log.isPending }} {onaction}
            onopen={(r) => { const h = held.find((x) => x.subject_id === r.subject); if (h) openFile(h, 'log'); }}>
            {#snippet cell({ row, col })}
              {#if col.id === 'value'}<span class="t-data" class:down={row.delta < 0}>{row.delta < 0 ? '-' : '+'}{dollars(row.value)}</span>
              {:else if col.id === 'change'}<span class="t-data">{row.change}</span>
              {:else if col.id === 'when'}<span class="t-data">{row.when}</span>
              {:else}<span class="name">{row.ticker}</span>{#if row.note}<span class="t-secondary muted sub">{row.note}</span>{/if}{/if}
            {/snippet}
            {#snippet empty()}
              <Empty status="success" count={0} type="first-use" screen="portfolio.log" heading="No changes logged yet." line="Every quantity you log prints a line here, with its price and your note." />
            {/snippet}
          </Table>
          {#if rows.length > 30}
            <p class="t-secondary more"><button type="button" class="link clear" aria-expanded={showAll} onclick={() => (showAll = !showAll)}>{showAll ? 'Show the 30 newest' : `Show all ${rows.length} lines`}</button></p>
          {/if}
        {/if}
      </section>
    </div>
  {/snippet}
  {#snippet inspector()}
    <Inspector open={inspOpen} kind="Position" onclose={() => (openId = null)}>
      {#if opened && pid}<PositionFile {pid} book={book?.name ?? null} h={opened} bind:tab={fileTab} bind:this={file$} onremoved={() => (openId = null)}
        research={rowOf(opened.subject_id)} asking={asking.sid === opened.subject_id ? asking.what : null}
        onresearch={(r) => book$?.askResearch(r)} onthesis={(r) => book$?.askThesis(r)} />{/if}
    </Inspector>
  {/snippet}
</Screen>
{#if pid}<BookResearch bind:this={book$} {pid} view={research.data} onasking={(sid, what) => (asking = { sid, what })} />{/if}

<style>
  .page { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-12); }
  .rest { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-12); transition: opacity var(--motion-enter) var(--ease-enter), translate var(--motion-enter) var(--ease-enter); }
  .rest.top { gap: var(--size-6); }
  .page[data-focus="true"] .rest { opacity: 0.16; translate: 0 24px; pointer-events: none; }
  .books-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--size-3); }
  .paper { display: inline-flex; align-items: center; gap: 6px; padding: 4px 10px; color: var(--fg); border: 1px solid var(--fg); clip-path: polygon(5px 0, 100% 0, 100% calc(100% - 5px), calc(100% - 5px) 100%, 0 100%, 0 5px); }
  .stage-sec { display: grid; }
  .reserve { min-height: 260px; padding-top: var(--size-6); }
  .muted { color: var(--fg-muted); }
  .down { color: var(--fg-danger); }
  .positions { display: grid; gap: var(--size-4); }
  .add { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3); padding-top: var(--size-3); }
  .book-acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  .review-link { color: var(--fg); font-weight: 500; text-decoration: underline; text-underline-offset: 3px; }
  .review-link:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .add-panel { padding: var(--size-4); border: 1px solid var(--fg); border-radius: var(--radius-md); box-shadow: 6px 6px 0 var(--card-shadow); }
  .exit-act { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); padding: var(--size-2) var(--size-3); border-bottom: 1px solid var(--border-subtle); color: var(--fg-danger-strong); background: var(--bg-danger-subtle); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 280px), 1fr)); gap: var(--size-6); padding-top: var(--size-2); }
  .list-wrap { display: grid; transition: opacity var(--motion-enter) var(--ease-enter); }
  .list-wrap[data-focus="true"] { opacity: 0.16; pointer-events: none; }
  .name { font-weight: 500; }
  .sub { display: block; }
  .clear { background: none; border: 0; padding: 0; font: inherit; color: inherit; cursor: pointer; }
  .more { margin: var(--size-3) 0 0; }
  /* The docked file stays in view while the cards scroll: its aside runs the page's full height, so sticky can hold. */
  :global([data-screen="portfolio"] > aside[data-region="inspector"]) { align-self: stretch; }
  @media (width < 1024px) { .page, .rest { gap: var(--size-8); } }
</style>
