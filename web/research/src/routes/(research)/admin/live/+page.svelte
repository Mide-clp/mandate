<script lang="ts">
  /*
    Activity (revamp, 11 Oct 2026): what the mandate is doing right now, a newsroom wire and a mission control at once.
    Masthead, then the ticker of today's book and ratings, the lede (server-composed from GET /api/activity) beside the
    stream note, then the desk: three pop-out cards in Home's language (AI services as pipes the work flows through,
    today's jobs as a grid of squares, failures by cause), each one figure, one plain line and a live illustration
    that opens into the full panel. Then the stage of AI sessions, and the 8/4 split: the wire of narrated events,
    newest first, with unread marks and the read marker, beside the queue grouped by state with bursts collapsed.
    Blocks rise into place as they scroll in. When the event stream drops, the live figures glitch in, hold a faint
    split under drifting scanlines with "Signal lost n s ago", and resolve on reconnect.
  */
  import { Screen, Lede, BlockHead, Columns, Skeleton, Inspector, PopCard } from '#lib/components';
  import { rise } from '#lib/motion/rise';
  import Banner from '#lib/shell/Banner.svelte';
  import { freshness } from '#lib/shell/freshness.svelte';

  import { ApiError } from '#lib/api';
  import { useActivity, useTape, useReadMarker, useMarkRead, useTickerBook, serverRows, liveRows, maxSeq } from '#lib/screens/activity/query';
  import { useSignal } from '#lib/screens/activity/stream.svelte';
  import { nextPhrase, kindWord } from '#lib/screens/activity/copy';
  import Signal from '#lib/screens/activity/Signal.svelte';
  import SignalNote from '#lib/screens/activity/SignalNote.svelte';
  import Ticker, { type TickItem } from '#lib/components/Ticker.svelte';
  import RunningStrip from '#lib/screens/activity/RunningStrip.svelte';
  import QueueBoard from '#lib/screens/activity/QueueBoard.svelte';
  import Wire from '#lib/screens/activity/Wire.svelte';
  import ServicePanel from '#lib/screens/activity/ServicePanel.svelte';
  import FailureList from '#lib/screens/activity/FailureList.svelte';
  import TodayFigures from '#lib/screens/activity/TodayFigures.svelte';
  import ServicePipes from '#lib/screens/activity/ServicePipes.svelte';
  import JobWaffle from '#lib/screens/activity/JobWaffle.svelte';
  import CauseBars from '#lib/screens/activity/CauseBars.svelte';
  import PressToggle from '#lib/screens/activity/PressToggle.svelte';
  import Stage, { type StageTab } from '#lib/screens/activity/Stage.svelte';
  import RailTool from '#lib/components/RailButton.svelte';
  import SessionTerminal from '#lib/screens/activity/SessionTerminal.svelte';
  import SessionDetail from '#lib/screens/activity/SessionDetail.svelte';
  import { fromRunning, fromRecent, sessionLines, caption, foldRepeats } from '#lib/screens/activity/session';
  import { createQuery } from '@tanstack/svelte-query';
  import { keys } from '#lib/query/keys';
  import { getRun } from '#lib/api';
  import { clockOrDate, elapsed } from '#lib/screens/activity/copy';

  const act = useActivity();
  const tapeQ = useTape(() => ({}));
  const marker = useReadMarker();
  const markRead = useMarkRead();
  const book = useTickerBook();
  const signal = useSignal();
  const mountedAt = Date.now();
  let unreadFirst = $state(false);

  // The stage: running sessions first, then the week's recent ones, filtered by the rail.
  let range = $state<'24h' | '7d'>('7d');
  let filter = $state<'all' | 'failed' | 'work'>('all');
  let follow = $state(true);
  let focus = $state(false);
  let selected = $state<string | null>(null);
  let step = $state(0);
  const FILTER_NEXT = { all: 'failed', failed: 'work', work: 'all' } as const;
  const FILTER_WORD = { all: 'All sessions', failed: 'Only sessions that stopped', work: 'Only sessions that took actions' } as const;
  const sessions = $derived.by(() => {
    if (!act.data) return [];
    const cut = freshnessCut(range);
    const past = (act.data.recent ?? []).map(fromRecent).filter((x) => Date.parse(x.startedAt) >= cut)
      .filter((x) => (filter === 'failed' ? x.status !== 'done' && x.status !== 'interrupted' : filter === 'work' ? x.actions > 0 : true));
    return foldRepeats([...act.data.running.map(fromRunning), ...past]).slice(0, 24);
  });
  function freshnessCut(r: '24h' | '7d') { return Math.floor(freshness.now / 60_000) * 60_000 - (r === '24h' ? 86_400_000 : 7 * 86_400_000); }
  // First pick: a running session, else the newest one that did real work, else the newest.
  $effect(() => { if (sessions.length && !sessions.some((x) => x.id === selected)) selected = (sessions.find((x) => x.live) ?? sessions.find((x) => x.actions > 0) ?? sessions[0]).id; });
  const cur = $derived(sessions.find((x) => x.id === selected) ?? null);
  const runQ = createQuery(() => ({ queryKey: keys.run.one(cur?.runId ?? 'none'), queryFn: () => getRun(cur!.runId!), enabled: !!cur?.runId, staleTime: cur?.live ? 0 : 600_000 }));
  const lines = $derived(cur ? sessionLines(cur, runQ.data && runQ.data.run.id === cur.runId ? runQ.data : undefined) : []);
  let lastSel: string | null = null;
  let settled = false;
  $effect(() => {
    const n = lines.length; const id = selected; const loading = !!cur?.runId && runQ.isPending;
    // A new session opens on its last line (why it ended, or what it is doing now) once its steps have loaded.
    if (id !== lastSel) { lastSel = id; settled = !loading; step = Math.max(0, n - 1); return; }
    if (!settled && !loading) { settled = true; step = Math.max(0, n - 1); return; }
    if (cur?.live && follow) step = Math.max(0, n - 1);
    else if (step > n - 1) step = Math.max(0, n - 1);
  });
  const tabs = $derived<StageTab[]>(sessions.map((x) => ({
    id: x.id, label: x.subject || x.who, live: x.live, tone: x.status === 'failed' ? 'bad' : null,
    sub: `${x.who} · ${x.live ? `running ${elapsed(freshness.now - Date.parse(x.startedAt))}` : (x.repeats ?? 1) > 1 ? `${x.repeats} stops, last ${clockOrDate(x.startedAt, freshness.now)}` : `${x.status === 'done' ? 'done' : x.status === 'interrupted' ? 'interrupted, picked up again' : 'stopped'} ${clockOrDate(x.startedAt, freshness.now)}`}`,
  })));
  const stepper = $derived(lines.length ? { label: `step ${step + 1} of ${lines.length}`, canPrev: step > 0, canNext: step < lines.length - 1, prev: () => { step = Math.max(0, step - 1); follow = false; }, next: () => { step = Math.min(lines.length - 1, step + 1); } } : null);
  const stageMeta = $derived(act.data ? `${act.data.running.length} running · ${sessions.length - act.data.running.length} recent · ${range === '7d' ? '7 days' : '24 hours'}` : '');

  const a = $derived(act.data);
  const markerAt = $derived(marker.data?.set && marker.data.at ? Date.parse(marker.data.at) : null);
  const server = $derived(serverRows(tapeQ.data));
  const wire = $derived([...liveRows(maxSeq(server), mountedAt, markerAt), ...server]);
  const unread = $derived(wire.filter((r) => (markerAt === null ? r.unread : Date.parse(r.at) > markerAt)).reduce((n, r) => n + (r.burst || 1), 0));
  const queued = $derived(a ? a.queue.waiting + a.queue.retrying + a.queue.queued : 0);
  const paused = $derived(a ? a.services.filter((s) => s.state !== 'usable') : []);
  const waitingWhy = $derived(paused.length ? paused.map((s) => `${s.name} ${s.state === 'no_key' ? 'has no key' : `is paused (${s.cause.toLowerCase()})`}`).join(' · ') : '');
  const sig = $derived(signal.state === 'offline' ? 'live' : signal.state);

  const ticker = $derived.by<TickItem[]>(() => {
    const out: TickItem[] = [];
    for (const h of book.data ?? []) {
      const pct = h.pnl_percent;
      out.push({ key: `b${h.subject_id}`, name: h.ticker, value: h.value !== null ? `$${Math.round(h.value).toLocaleString('en-US')}` : undefined, change: pct === null || pct === undefined ? undefined : `${pct >= 0 ? '+' : '-'}${Math.abs(pct).toFixed(1)}%`, tone: pct === null || pct === undefined ? null : pct >= 0 ? 'up' : 'down' });
    }
    const t = a?.today.ticker ?? [];
    if (t.length) {
      out.push({ key: 'c-today', chip: 'Rated and passed today' });
      for (const [i, it] of t.slice(0, 16).entries()) out.push({ key: `t${i}`, name: it.name, value: it.kind === 'rated' ? (it.score !== null && it.score !== undefined ? `${Math.round(it.score)}/100` : it.word) : 'passed safety checks' });
    }
    if (a) out.push({ key: 'c-q', chip: 'Queue' }, { key: 'q', name: `${queued} waiting`, value: a.running.length ? `${a.running.length} running` : 'nothing running' });
    return out;
  });

  const done = $derived(a ? Object.values(a.today.done).reduce((n, v) => n + v, 0) : null);
  const doneSub = $derived(a ? Object.entries(a.today.done).sort((x, y) => y[1] - x[1]).slice(0, 2).map(([k, n]) => `${n} ${kindWord(k, n)}`).join(', ') || 'nothing finished yet' : '');
  const cells = $derived([
    { label: 'Jobs done', value: done, sub: doneSub },
    { label: 'Jobs failed', value: a?.today.failed ?? null, sub: 'since 00:00 UTC' },
    { label: 'Passed checks', value: a?.today.passed ?? null, sub: a ? `${a.today.rejected} rejected` : '' },
    { label: 'Ratings', value: a?.today.rated ?? null, sub: 'initial screens and deep dives' },
  ]);
  const apiLine = (path: string, e: unknown) => `GET ${path} returned ${e instanceof ApiError ? e.status : 'an error'}: ${(e as Error)?.message ?? 'no response'}.`;
  // The desk: each card says one thing; its panel has the rest.
  const svcWord = (s: { state: string; cause: string }) => (s.state === 'no_key' ? 'no key' : (s.cause || 'paused').toLowerCase());
  const svcLine = $derived(a ? (paused.length ? `${paused.map((s) => `${s.name}: ${svcWord(s)}`).join('; ')}. Jobs wait until they come back.` : 'Every AI service is answering, so jobs go straight through.') : '');
  const todayLine = $derived(a ? `${a.today.failed} failed, ${a.today.passed} passed the safety checks and ${a.today.rated} got a rating.` : '');
  const topFail = $derived(a ? [...a.failures.groups].sort((x, y) => y.count - x.count)[0] : undefined);
  const failLine = $derived(a ? (topFail ? `Mostly one cause: ${topFail.cause} (${topFail.count} in the ${a.failures.window}).` : `Nothing failed in the ${a.failures.window}.`) : '');
  const oldest = $derived(a?.queue.groups.reduce<string | null>((m, g) => (!m || g.oldest < m ? g.oldest : m), null));
</script>

<Screen id="live" title="Activity" mastMeta={a ? `${queued} waiting · ${a.running.length} running` : undefined}>
  {#snippet decision()}
    <div class="activity">
      <div class:stepaside={focus}><Ticker items={ticker} label="Today's portfolio, ratings and queue" stamp={{ word: 'Today', tone: 'live' }} look="rule" /></div>
      {#if act.isError}
        <Banner kind="unavailable" heading="Mandate is not answering." text={apiLine('/api/activity', act.error)} action={{ label: 'Retry', onclick: () => act.refetch() }} />
      {/if}
      <div class="lead" class:stepaside={focus}>
        <div class="lmain">
          {#if a}
            <Signal state={sig} fresh={signal.fresh}>
              <Lede kicker="Right now" figure={a.lede.count > 0 ? a.lede.count : null} head={a.lede.head} detail={a.lede.detail} />
            </Signal>
          {:else if act.isPending}
            <Skeleton lines={2} />
          {/if}
        </div>
        <div class="lside">
          <SignalNote {signal} now={freshness.now} />
          {#if a}
            <p class="t-secondary nx">{nextPhrase(a.next_expected, freshness.now)}</p>
          {/if}
        </div>
      </div>

      <section class="deskwrap" class:stepaside={focus} aria-labelledby="adesk-h">
        <BlockHead id="adesk-h" label="The desk" meta="Open any card for the full picture" />
        {#if a}
          <div class="desk">
            <PopCard id="a-services" i={0} kicker="AI services" title="Which AI services are working" line={svcLine}>
              {#snippet figure()}{#if paused.length}<span class="down">{a.services.length - paused.length} of {a.services.length}</span><small class="unit"> usable</small>{:else}All usable{/if}{/snippet}
              {#snippet viz()}<ServicePipes services={a.services} />{/snippet}
              {#snippet detail()}
                <ServicePanel services={a.services} now={freshness.now} />
                <p class="t-secondary dnote">{nextPhrase(a.next_expected, freshness.now)} <a class="link" href="/research/admin/ops">Open system status</a> to use a service now or pause one.</p>
              {/snippet}
            </PopCard>
            <PopCard id="a-today" i={1} kicker="Today" title="Today, since 00:00 UTC" line={todayLine}>
              {#snippet figure()}{done ?? 'not known'}<small class="unit"> jobs done</small>{/snippet}
              {#snippet viz()}<JobWaffle done={done ?? 0} failed={a.today.failed} />{/snippet}
              {#snippet detail()}
                <TodayFigures {cells} />
                <p class="t-secondary dnote">Finished today: {doneSub}. The day is counted in UTC.</p>
              {/snippet}
            </PopCard>
            <PopCard id="a-failures" i={2} kicker="Failures" title={`What failed in the ${a.failures.window}`} line={failLine}>
              {#snippet figure()}{a.failures.total}<small class="unit"> failed</small>{/snippet}
              {#snippet viz()}<CauseBars groups={a.failures.groups} window={a.failures.window} />{/snippet}
              {#snippet detail()}
                {#if a.failures.groups.length}<FailureList groups={a.failures.groups} now={freshness.now} />{:else}<p class="t-secondary dnote">Nothing failed in the {a.failures.window}.</p>{/if}
                <p class="t-secondary dnote"><a class="link" href="/research/admin/ops">Open system status</a> for raw errors, every job and the AI service controls.</p>
              {/snippet}
            </PopCard>
          </div>
        {:else if act.isPending}<Skeleton lines={4} />{/if}
      </section>

      {#if a}
        <Stage id="activity" label="AI sessions" meta={stageMeta} {tabs} bind:selected bind:focus tabsLabel="AI sessions, running first"
          caption={cur ? caption(cur, runQ.data, freshness.now) : undefined} {stepper} detailTitle={cur ? `${cur.who}${cur.subject ? ` · ${cur.subject}` : ''}` : 'Details'}
          hint="Left and Right switch sessions · [ and ] step through · F to focus">
          {#snippet rail()}
            <RailTool label="Range" tip={`Showing ${range === '7d' ? 'the last 7 days' : 'the last 24 hours'}; press for ${range === '7d' ? '24 hours' : '7 days'}`} text={range === '7d' ? '7d' : '24h'} onclick={() => (range = range === '7d' ? '24h' : '7d')} />
            <RailTool label="Filter" tip={`${FILTER_WORD[filter]}; press for ${FILTER_WORD[FILTER_NEXT[filter]].toLowerCase()}`} glyph={filter === 'failed' ? 'circle-x' : filter === 'work' ? 'activity' : 'text'} pressed={filter !== 'all'} onclick={() => (filter = FILTER_NEXT[filter])} />
            <RailTool label="Follow live" tip="Ride the newest step while a session runs" glyph="play" pressed={follow} onclick={() => (follow = !follow)} />
            <RailTool label="Focus" tip="Study the session without the rest of the page" kbd="F" glyph="panel-left-close" pressed={focus} onclick={() => (focus = !focus)} />
          {/snippet}
          {#snippet stage()}
            <Signal state={sig} fresh={signal.fresh}>
              {#if cur}
                <SessionTerminal {lines} bind:current={step} live={cur.live} loading={!!cur.runId && runQ.isPending} />
              {:else}
                <div class="noses"><RunningStrip sessions={[]} now={freshness.now} status={act.status} next={`No AI session in the ${range === '7d' ? 'last 7 days' : 'last 24 hours'}${filter !== 'all' ? ' matches the filter' : ''}. ${nextPhrase(a.next_expected, freshness.now)}`} /></div>
              {/if}
            </Signal>
          {/snippet}
          {#snippet detail()}
            {#if cur}<SessionDetail s={cur} line={lines[step]} now={freshness.now} />{:else}<p class="t-secondary quiet">Nothing to show.</p>{/if}
          {/snippet}
        </Stage>
      {:else if act.isPending}<Skeleton lines={6} />{/if}

      <div class="block" class:stepaside={focus} {@attach rise(0)}>
      <Columns>
        {#snippet main()}
          <section aria-labelledby="wire-h" aria-busy={tapeQ.isPending ? 'true' : undefined}>
            <BlockHead id="wire-h" label="The wire" meta={`newest first · ${unread} unread`} />
            <div class="tools">
              <PressToggle bind:pressed={unreadFirst} label="Show unread first" />
              <button type="button" class="link t-secondary" disabled={markRead.isPending || unread === 0} onclick={() => markRead.mutate()}>{markRead.isPending ? 'Marking...' : 'Mark all read'}</button>
              <a class="link t-secondary end" href="/research/admin/tape">Activity log</a>
            </div>
            {#if tapeQ.isError}
              <Banner kind="unavailable" heading="The activity log is not answering." text={apiLine('/api/tape', tapeQ.error)} action={{ label: 'Retry', onclick: () => tapeQ.refetch() }} />
            {:else if tapeQ.data}
              <Signal state={sig} fresh={signal.fresh}>
                {#if wire.length}
                  <Wire rows={wire} marker={markerAt} {unreadFirst} limit={16} moreHref="/research/admin/tape" now={freshness.now} />
                {:else}
                  <p class="t-secondary quiet">Nothing happened in the last 24 hours.</p>
                {/if}
              </Signal>
            {:else}<Skeleton lines={4} />{/if}
          </section>
        {/snippet}
        {#snippet side()}
          <section aria-labelledby="queue-h">
            <BlockHead id="queue-h" label="Queue" meta={a ? (queued ? `${queued} ${queued === 1 ? 'job' : 'jobs'}${oldest ? ' · grouped by state' : ''}` : 'empty') : ''} />
            <p class="t-secondary qlink"><a class="link" href="/research/admin/queue">See the whole queue</a> in the order the worker takes it, with when each starts.</p>
            {#if a}
              {#if queued}
                <QueueBoard groups={a.queue.groups} {waitingWhy} now={freshness.now} />
              {:else}
                <p class="t-secondary quiet">Nothing is queued. {nextPhrase(a.next_expected, freshness.now)}</p>
              {/if}
            {:else if act.isPending}<Skeleton lines={3} height="var(--row-decision)" />{/if}
          </section>
        {/snippet}
      </Columns>
      </div>
    </div>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}{/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Job" />{/snippet}
</Screen>

<style>
  .activity { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); }
  .lead { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-4); }
  @media (width >= 1024px) { .lead { grid-template-columns: minmax(0, 8fr) minmax(0, 4fr); gap: 0 var(--size-12); align-items: start; } }
  .lside { display: grid; gap: var(--size-2); padding: var(--size-1) 0 var(--size-6); }
  .nx { margin: 0; color: var(--fg-muted); }
  /* The desk: Home's bento of pop-out cards; three across on a desk, two on a tablet, one in the hand. */
  .desk { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-5); margin-top: var(--size-4); }
  @media (width < 1024px) { .desk { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (width < 640px) { .desk { grid-template-columns: minmax(0, 1fr); } }
  .unit { margin-left: 0.15em; font-size: var(--text-h2); letter-spacing: 0; color: var(--fg-muted); font-weight: 400; }
  .down { color: var(--fg-danger); }
  .dnote { margin: var(--size-4) 0 0; color: var(--fg-muted); }
  /* Blocks under the stage rise into place as they scroll in (lib/motion/rise.ts); nothing is left transformed. */
  @media (prefers-reduced-motion: no-preference) {
    .block:global([data-rise="wait"]) { opacity: 0; }
    .block:global([data-rise="in"]) { animation: ac-rise 600ms var(--ease-studio) backwards; }
  }
  @keyframes -global-ac-rise { from { opacity: 0; transform: perspective(1200px) translateY(32px) rotateX(6deg); } }
  .stepaside { display: none; }
  .noses { padding: var(--size-4); border: 1px dashed var(--border); border-radius: var(--radius-lg); }
  .tools { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-4); margin-top: var(--size-2); }
  .tools .end { margin-left: auto; }
  .link { padding: 0; background: none; border: 0; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }
  .link:disabled { color: var(--fg-muted); text-decoration: none; }
  .quiet { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .qlink { margin: var(--size-2) 0 0; color: var(--fg-muted); }
</style>
