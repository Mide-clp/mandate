<script lang="ts">
  /*
    Daily portfolio review (14 Oct 2026; operator: "there should be an mandate workflow that research my position in
    general build a case and thesis, then recommend similar assets ... probably make it a daily job"). Under Portfolio.
    The lede is the day's summary line (the tape's own sentence) with the day picker; beside it the review's switch and
    what it costs (ReviewSettingsCard, with Run now). Then each position: its status word, what changed (computed in
    code), its thesis chip, the AI's note once written and what would be worth a look, as a research note; the deep
    dives the review queued today and the ones waiting for the following days with why; the ideas it added to
    Portfolio ideas, each with the position it fits next to; and what the review spent today. Every figure and
    sentence is the core's (GET /api/portfolio/review). Nothing here buys or sells: the paper book only changes when
    you add to it yourself.
    Hooks: [data-review-item={ticker}][data-status], [data-review-queued], [data-review-waiting], [data-review-idea={symbol}],
    [data-review-cost].
  */
  import { Screen, Inspector, Lede, BlockHead, Empty, Skeleton, Chip } from '#lib/components';
  import Banner from '#lib/shell/Banner.svelte';
  import ThesisChip from '#lib/components/thesis/ThesisChip.svelte';
  import ReviewSettingsCard from '#lib/screens/portfolio/ReviewSettingsCard.svelte';
  import { useReview } from '#lib/screens/portfolio/query';
  import { STATUS_WORD, STATUS_TONE, noteLine, money } from '#lib/screens/portfolio/research';
  import { price, longDay, clock } from '#lib/screens/portfolio/words';

  let day = $state<string | null>(null);
  const review = useReview(() => day);
  const v = $derived(review.data);
  const r = $derived(v?.review ?? null);
  const dayWord = (d: string) => longDay(`${d}T12:00:00Z`);
  const errorOf = (q: { isError: boolean; error: unknown }) => (q.isError ? `GET /api/portfolio/review returned ${(q.error as { status?: number })?.status ?? 'an error'}: ${(q.error as Error)?.message ?? 'no response'}.` : '');
  const ledeDetail = $derived(!r ? '' : `${r.trigger === 'you' ? 'Run by you' : 'Run on schedule'} at ${clock(r.started_at)}${r.status === 'failed' ? `; it failed: ${r.error ?? 'no reason given'}` : ''}. Notes arrive within minutes of the run; this page reads them as they land.`);
  const cost = $derived(v?.cost_today);
  const usd = (n: number | undefined) => (n === undefined ? 'n/a' : n === 0 ? '$0.00' : (money(n) ?? 'n/a'));
</script>

<Screen id="portfolio-review" title="Daily portfolio review">
  {#snippet decision()}
    {#if review.isError && !v}
      <Banner kind="unavailable" heading="The daily review is not answering." text={errorOf(review)} action={{ label: 'Retry', onclick: () => review.refetch() }} />
    {:else}
      <div class="top">
        <div class="lead">
          {#if !v}<Skeleton lines={3} />
          {:else if r}
            <Lede kicker={`Daily portfolio review · ${dayWord(r.day)}`} figure={String(r.positions)} head={r.line} detail={ledeDetail} />
            {#if v.days.length > 1}
              <label class="pick t-secondary"><span class="t-label lab">Day</span>
                <select class="sel" value={day ?? r.day} onchange={(e) => (day = (e.currentTarget as HTMLSelectElement).value)} data-review-day>
                  {#each v.days as d (d)}<option value={d}>{dayWord(d)}</option>{/each}
                </select>
              </label>
            {/if}
          {:else}
            <Empty status="success" count={0} type="first-use" screen="portfolio-review.none" replacesHeading heading="No review yet."
              line="Turn the daily review on, or run it now: each open position gets a note, a deep dive only when it needs one, and similar assets go on Portfolio ideas." />
          {/if}
        </div>
        <div class="side"><ReviewSettingsCard settings={v?.settings} runnable /></div>
      </div>
    {/if}
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    {#if v && r}
      <div class="sections">
        <section aria-labelledby="rv-pos-h">
          <BlockHead id="rv-pos-h" label="Each position" meta={`${v.items.length} reviewed · what changed, its thesis, the note`} />
          {#if !v.items.length}
            <Empty status="success" count={0} type="no-results" screen="portfolio-review.items" heading="No open positions that day." line="The review notes every open position in every book; currencies and cash are left out." />
          {:else}
            <ol class="items">
              {#each v.items as it (it.id)}
                <li class="item" data-review-item={it.ticker} data-status={it.status}>
                  <header class="ih">
                    <a class="tk" href={`/research/assets/${encodeURIComponent(it.subject_id)}`}>{it.ticker}</a>
                    <span class="t-caption muted">{it.book} book{it.price !== null ? ` · ${price(it.price)}` : ''}</span>
                    <Chip tone={STATUS_TONE[it.status]}>{STATUS_WORD[it.status]}</Chip>
                    <ThesisChip subjectId={it.subject_id} state={it.thesis_state} name={it.ticker} />
                  </header>
                  {#if it.changes.length}
                    <ul class="changes">{#each it.changes as c (c)}<li class="t-secondary">{c}</li>{/each}</ul>
                  {/if}
                  <p class="t-body note" data-note-state={it.note_state}><span class="t-label lab">Note</span> {noteLine(it)}</p>
                  <p class="t-secondary act"><span class="t-label lab">Worth a look</span> {it.action}</p>
                </li>
              {/each}
            </ol>
          {/if}
        </section>

        <section aria-labelledby="rv-dives-h">
          <BlockHead id="rv-dives-h" label="Deep dives" meta={`${v.queued.length} queued that day · ${v.waiting.length} waiting`} />
          {#if !v.queued.length && !v.waiting.length}
            <p class="t-secondary muted">No position needed a deep dive: each has recent research and a thesis that holds.</p>
          {:else}
            <ul class="rows">
              {#each v.queued as e (e.id)}
                <li data-review-queued={e.ticker}><a class="tk-s" href={`/research/assets/${encodeURIComponent(e.subject_id)}`}>{e.ticker}</a>
                  <span class="t-secondary">Queued: {e.word}{e.detail ? ` (${e.detail})` : ''}.</span>
                  <span class="t-caption muted">{e.job_status ? `Its deep dive is ${e.job_status}.` : ''}{e.status === 'done' ? ' Its research landed.' : ''}</span></li>
              {/each}
              {#each v.waiting as e (e.id)}
                <li data-review-waiting={e.ticker}><a class="tk-s" href={`/research/assets/${encodeURIComponent(e.subject_id)}`}>{e.ticker}</a>
                  <span class="t-secondary">Waiting: {e.word}{e.detail ? ` (${e.detail})` : ''}.</span>
                  <span class="t-caption muted">Asked for {longDay(e.created_at)}; goes before newer ones.</span></li>
              {/each}
            </ul>
            {#if v.waiting.length && v.waiting_why}<p class="t-caption muted">They wait because {v.waiting_why}.</p>{/if}
          {/if}
        </section>

        <section aria-labelledby="rv-ideas-h">
          <BlockHead id="rv-ideas-h" label="Ideas added" meta="similar assets, mid to high cap, on Portfolio ideas" />
          {#if !v.ideas.length}
            <p class="t-secondary muted">No new idea that day: what passed the size and safety floors is already on the list, or nothing related was found.</p>
          {:else}
            <ul class="rows">
              {#each v.ideas as idea (idea.id)}
                <li data-review-idea={idea.symbol}>
                  <a class="tk-s" href={`/research/assets/${encodeURIComponent(idea.subject_id)}`}>{idea.symbol}</a>
                  <span class="t-secondary">next to {idea.source_ticker}{idea.rejected ? ', rejected' : ''}</span>
                  <span class="t-secondary why">{idea.why_line || idea.reason}</span>
                </li>
              {/each}
            </ul>
          {/if}
          {#if v.ideas_list_id}<p class="t-secondary"><a class="lnk" href={`/research/watchlist?list=${encodeURIComponent(v.ideas_list_id)}`}>Open Portfolio ideas</a> to research one or add it to the paper book.</p>{/if}
        </section>

        <section aria-labelledby="rv-cost-h">
          <BlockHead id="rv-cost-h" label="What it cost that day" meta="from the ledger" />
          <dl class="cost" data-review-cost>
            <div><dt class="t-label">Notes</dt><dd class="t-data">{usd(cost?.notes_usd)}</dd></div>
            <div><dt class="t-label">Idea lines</dt><dd class="t-data">{usd(cost?.lines_usd)}</dd></div>
            <div><dt class="t-label">Deep dives</dt><dd class="t-data">{cost?.deep_dives ?? 0} · {usd(cost?.deep_dives_usd)}</dd></div>
            <div><dt class="t-label">In all</dt><dd class="t-data">{usd(cost?.total_usd)}</dd></div>
          </dl>
          <p class="t-caption muted">Notes and idea lines are paid from the Portfolio jobs budget, deep dives from Deep research's.</p>
        </section>
      </div>
    {:else if v}
      <Empty status="success" count={0} type="first-use" screen="portfolio-review.list" heading="Nothing reviewed yet." line="The first review lists every open position here." />
    {:else}<Skeleton lines={6} />{/if}
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Position" />{/snippet}
</Screen>

<style>
  .top { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 440px); gap: var(--size-8); align-items: start; }
  .lead { display: grid; gap: var(--size-4); min-width: 0; }
  .side { min-width: 0; }
  .pick { display: inline-flex; align-items: center; gap: var(--size-2); }
  .sel { height: var(--size-8); padding: 0 var(--size-2); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--bg-app); color: var(--fg); font: inherit; }
  .sel:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .lab, .muted { color: var(--fg-muted); }
  .sections { display: grid; gap: var(--size-10); }
  .items { display: grid; gap: var(--size-4); margin: var(--size-3) 0 0; padding: 0; list-style: none; }
  .item { display: grid; gap: var(--size-2); padding: var(--size-4); border: 1px solid var(--border-subtle); border-left: 3px solid var(--fg-muted); border-radius: var(--radius-md); min-width: 0; }
  .item[data-status="attention"] { border-left-color: var(--solid-danger); }
  .item[data-status="watch"] { border-left-color: var(--fg-warning-strong); }
  .item[data-status="steady"] { border-left-color: var(--fg-success); }
  .ih { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); min-width: 0; }
  .tk { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); font-weight: 500; color: var(--fg); text-decoration: none; }
  .tk:hover { text-decoration: underline; text-underline-offset: 3px; }
  .tk:focus-visible, .tk-s:focus-visible, .lnk:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .changes { display: grid; gap: 2px; margin: 0; padding-left: var(--size-5); }
  p { margin: 0; }
  .note, .act { overflow-wrap: anywhere; }
  .rows { display: grid; gap: var(--size-2); margin: var(--size-3) 0 var(--size-2); padding: 0; list-style: none; }
  .rows li { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--size-1) var(--size-3); padding-bottom: var(--size-2); border-bottom: 1px solid var(--border-subtle); min-width: 0; }
  .tk-s { font-weight: 500; color: var(--fg); }
  .why { flex-basis: 100%; overflow-wrap: anywhere; }
  .lnk { color: var(--fg); font-weight: 500; text-decoration: underline; text-underline-offset: 3px; }
  .cost { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--size-3); margin: var(--size-3) 0 var(--size-2); }
  .cost div { display: grid; gap: 2px; }
  .cost dt { color: var(--fg-muted); }
  .cost dd { margin: 0; }
  @media (width < 1024px) { .top { grid-template-columns: minmax(0, 1fr); gap: var(--size-6); } .cost { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
