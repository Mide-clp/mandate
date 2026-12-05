<script lang="ts">
  /*
    Activity log (was the Tape): every narrated step the mandate took, one line each, newest first, with day ornaments,
    unread marks and the read marker. Filters: everything or what needs attention (GET /api/tape?tab=priority), the
    last day or the last week, a text filter, Show unread first, and Pause the feed (new lines buffer and land on
    Resume). Side: who wrote the log, the read marker with Mark all read, and the live feed's state.
  */
  import { page } from '$app/state';
  import { Screen, Lede, BlockHead, Columns, Skeleton, Inspector } from '#lib/components';
  import Banner from '#lib/shell/Banner.svelte';
  import { freshness } from '#lib/shell/freshness.svelte';
  import { tape } from '#lib/events/store.svelte';
  import { ApiError } from '#lib/api';
  import { useTape, useReadMarker, useMarkRead, serverRows, liveRows, maxSeq } from '#lib/screens/activity/query';
  import { useSignal } from '#lib/screens/activity/stream.svelte';
  import { logDetail, actorWord, clockOrDate, dayKey, dayLabel } from '#lib/screens/activity/copy';
  import Signal from '#lib/screens/activity/Signal.svelte';
  import SignalNote from '#lib/screens/activity/SignalNote.svelte';
  import Wire from '#lib/screens/activity/Wire.svelte';
  import PressToggle from '#lib/screens/activity/PressToggle.svelte';
  import ActorBars from '#lib/screens/activity/ActorBars.svelte';
  import Stage from '#lib/screens/activity/Stage.svelte';
  import RailTool from '#lib/components/RailButton.svelte';
  import DayStrip from '#lib/screens/activity/DayStrip.svelte';
  import { hhmm } from '#lib/screens/activity/copy';

  let tab = $state<'all' | 'priority'>('all');
  // ?before=YYYY-MM-DD (the digest's "Open the Activity log before {day}"): the 7 days that ended at that UTC midnight.
  const before = $derived.by(() => { const v = page.url.searchParams.get('before'); const t = v && /^\d{4}-\d{2}-\d{2}$/.test(v) ? Date.parse(`${v}T00:00:00Z`) : NaN; return Number.isNaN(t) ? null : t; });
  const beforeDay = $derived(before === null ? '' : new Date(before).toUTCString().slice(5, 11).replace(/^0/, ''));
  let range = $state<'day' | 'week'>('day');
  const wk = $derived(range === 'week' || before !== null);
  let q = $state('');
  let unreadFirst = $state(false);
  let limit = $state(80);
  let paused = $state(tape.paused);
  const mountedAt = Date.now();
  // The window start is fixed when the range is chosen, so the query key holds still between renders.
  const since = $derived(before !== null ? null : range === 'week' ? new Date(Math.floor((mountedAt - 7 * 86_400_000) / 60_000) * 60_000).toISOString() : null);
  const tapeQ = useTape(() => ({ since, until: before === null ? null : new Date(before).toISOString(), tab: tab === 'priority' ? 'priority' : null }));
  const marker = useReadMarker();
  const markRead = useMarkRead();
  const signal = useSignal();

  const markerAt = $derived(marker.data?.set && marker.data.at ? Date.parse(marker.data.at) : null);
  const server = $derived(serverRows(tapeQ.data));
  // the same set as the core's narrate.Priority (interrupted since migration 0031)
  const PRIORITY = new Set(['errored', 'cooled_down', 'released', 'retried', 'cancelled', 'topped_up', 'stopped', 'resumed', 'finished', 'interrupted']);
  const all = $derived(before !== null ? server : [...liveRows(maxSeq(server), mountedAt, markerAt).filter((r) => tab === 'all' || PRIORITY.has(r.verb)), ...server]);
  const needle = $derived(q.trim().toLowerCase());
  const matched = $derived(needle ? all.filter((r) => `${r.sentence} ${r.actor} ${(r.rows ?? []).map((x) => x.sentence).join(' ')}`.toLowerCase().includes(needle)) : all);

  // The stage: the window as bins (hours over a day, six hours over a week); pick one to read it, pin it to filter.
  let focus = $state(false);
  let pinned = $state(false);
  let bin = $state(-1);
  const bins = $derived.by(() => {
    const size = wk ? 6 * 3_600_000 : 3_600_000;
    const n = wk ? 28 : 24;
    const end = before ?? Math.ceil((freshness.now + 1) / size) * size;
    const out = Array.from({ length: n }, (_, i) => ({ start: end - (n - i) * size, end: end - (n - i - 1) * size, n: 0, failed: 0 }));
    for (const r of matched) {
      const t = Date.parse(r.at); const i = Math.floor((t - out[0].start) / size);
      if (i < 0 || i >= n) continue;
      out[i].n += r.burst || 1; if (r.error) out[i].failed += r.burst || 1;
    }
    return out;
  });
  // Until the operator picks, the stage follows the newest bar that has lines.
  $effect(() => { if (!tapeQ.data) return; if (bin < 0 || bin >= bins.length) { let i = bins.length - 1; while (i > 0 && !bins[i].n) i--; bin = i; } });
  const sel = $derived(bins[Math.max(0, bin)]);
  const rows = $derived(pinned && sel ? matched.filter((r) => { const t = Date.parse(r.at); return t >= sel.start && t < sel.end; }) : matched);
  const inBin = $derived(sel ? matched.filter((r) => { const t = Date.parse(r.at); return t >= sel.start && t < sel.end; }) : []);
  const binActors = $derived.by(() => { const m: Record<string, number> = {}; for (const r of inBin) m[actorWord(r.actor)] = (m[actorWord(r.actor)] ?? 0) + (r.burst || 1); return Object.entries(m).sort((a, b) => b[1] - a[1]).slice(0, 4); });
  const binLabel = $derived(sel ? `${hhmm(sel.start)} to ${hhmm(sel.end)}${wk ? ` · ${new Date(sel.start).toUTCString().slice(0, 11)}` : ''}` : '');
  const stageCaption = $derived(sel ? (sel.n ? `Between ${hhmm(sel.start)} and ${hhmm(sel.end)} Mandate wrote ${sel.n} ${sel.n === 1 ? 'line' : 'lines'}; ${sel.failed ? `${sel.failed} ${sel.failed === 1 ? 'was a failure' : 'were failures'}` : 'nothing failed'}.` : `Nothing was written between ${hhmm(sel.start)} and ${hhmm(sel.end)}.`) : '');
  const stepper = $derived({ label: binLabel, canPrev: bin > 0, canNext: bin < bins.length - 1, prev: () => { bin = Math.max(0, bin - 1); }, next: () => { bin = Math.min(bins.length - 1, bin + 1); } });
  const lines = $derived(rows.reduce((n, r) => n + (r.burst || 1), 0));
  const unread = $derived(rows.filter((r) => (markerAt === null ? r.unread : Date.parse(r.at) > markerAt)).reduce((n, r) => n + (r.burst || 1), 0));
  const actors = $derived.by(() => {
    // eslint-disable-next-line svelte/prefer-svelte-reactivity -- local to the derived
    const m = new Map<string, { name: string; n: number; failed: number }>();
    for (const r of rows) { const k = actorWord(r.actor); const e = m.get(k) ?? { name: k, n: 0, failed: 0 }; e.n += r.burst || 1; if (r.error) e.failed += r.burst || 1; m.set(k, e); }
    return [...m.values()].sort((a, b) => b.n - a.n).slice(0, 8);
  });
  const days = $derived([...new Set(rows.map((r) => dayKey(r.at)))]);
  const windowWord = $derived(before !== null ? `7 days before ${beforeDay}` : range === 'week' ? 'last 7 days' : 'last 24 hours');
  const head = $derived(`${lines === 1 ? 'line' : 'lines'} in the ${windowWord}${tab === 'priority' ? ' that need attention' : ''}${needle ? ` matching "${q.trim()}"` : ''}.`);
  const apiLine = (e: unknown) => `GET /api/tape returned ${e instanceof ApiError ? e.status : 'an error'}: ${(e as Error)?.message ?? 'no response'}.`;
  const sig = $derived(signal.state === 'offline' ? 'live' : signal.state);
</script>

<Screen id="tape" title="Activity log" mastMeta={`${unread} unread`}>
  {#snippet decision()}
    <div class="page">
        <div class="lead" class:stepaside={focus}>
          {#if tapeQ.data}
            <Signal state={sig} fresh={signal.fresh}><Lede kicker="Activity log" figure={lines} {head} detail={logDetail(rows)} /></Signal>
            {#if before !== null}<p class="t-secondary back" data-before>Showing the 7 days before {beforeDay}. <a class="link" href="/research/admin/tape">Back to the latest</a></p>{/if}
          {:else if tapeQ.isPending}<Skeleton lines={2} />{/if}
        </div>
        {#if tapeQ.data}
          <Stage id="log" label="The day by the hour" meta={wk ? '7 days, six-hour bars' : '24 hours, one bar an hour'} tabs={[]} order={bin} selected={String(bin)} bind:focus tabsLabel="Hours"
            caption={stageCaption} {stepper} detailTitle={binLabel} hint="Left and Right pick an hour · [ and ] step · F to focus">
            {#snippet rail()}
              <RailTool label="Range" tip={`Showing ${windowWord}; press for ${range === 'week' ? '24 hours' : '7 days'}`} text={range === 'week' ? '7d' : '24h'} onclick={() => { range = range === 'week' ? 'day' : 'week'; bin = -1; }} />
              <RailTool label="Needs attention" tip="Only failures, pauses and other lines that ask something of you" glyph="triangle-alert" pressed={tab === 'priority'} onclick={() => (tab = tab === 'priority' ? 'all' : 'priority')} />
              <RailTool label="Only this hour" tip="Filter the lines below to the picked bar" glyph="search" pressed={pinned} onclick={() => (pinned = !pinned)} />
              <RailTool label="Focus" tip="Study the day without the rest of the page" kbd="F" glyph="panel-left-close" pressed={focus} onclick={() => (focus = !focus)} />
            {/snippet}
            {#snippet stage()}
              <Signal state={sig} fresh={signal.fresh}><DayStrip {bins} bind:selected={bin} label={`Lines by ${wk ? 'six hours' : 'hour'}, Left and Right to pick`} /></Signal>
            {/snippet}
            {#snippet detail()}
              <p class="t-label k">{wk ? 'Six hours' : 'The hour'}</p>
              <h3 class="bl">{binLabel}</h3>
              <p class="t-data nums"><span>{sel?.n ?? 0} lines</span><span class:bad={!!sel?.failed}>{sel?.failed ?? 0} failed</span></p>
              <ul class="ba">{#each binActors as [n, c] (n)}<li><span>{n}</span><span class="t-data">{c}</span></li>{/each}</ul>
              {#if inBin.length}<p class="t-secondary m">Last line: {inBin[0].sentence}</p>{/if}
              <button type="button" class="link t-secondary" onclick={() => (pinned = !pinned)}>{pinned ? 'Show every hour below' : 'Show only this hour below'}</button>
            {/snippet}
          </Stage>
        {/if}
    <div class:stepaside={focus}>
    <Columns>
      {#snippet main()}
        <section aria-labelledby="lines-h" aria-busy={tapeQ.isPending ? 'true' : undefined}>
          <BlockHead id="lines-h" label={pinned ? `Lines from ${binLabel}` : 'Every line'} meta={`newest first · ${windowWord}`} />
          <div class="tools" role="group" aria-label="Filter the log">
            <label class="find"><span class="sr-only">Filter lines by text</span><input type="search" class="t-body" placeholder="Filter: a coin, an AI, a word" bind:value={q} /></label>
          </div>
          <div class="tools sub">
            <PressToggle bind:pressed={unreadFirst} label="Show unread first" />
            <PressToggle bind:pressed={paused} label={paused ? 'Feed paused' : 'Pause the feed'} onchange={() => tape.togglePause()} />
          </div>
          {#if tapeQ.isError}
            <Banner kind="unavailable" heading="The activity log is not answering." text={apiLine(tapeQ.error)} action={{ label: 'Retry', onclick: () => tapeQ.refetch() }} />
          {:else if tapeQ.data}
            {#if rows.length}
              <Signal state={sig} fresh={signal.fresh}><Wire {rows} marker={markerAt} {unreadFirst} {limit} now={freshness.now} details /></Signal>
              {#if rows.length > limit}
                <p class="t-secondary endline"><button type="button" class="link" onclick={() => (limit += 80)}>Show {Math.min(80, rows.length - limit)} more</button> · {rows.length - limit} older entries in the {windowWord}</p>
              {:else}
                <p class="t-secondary endline">End of the {windowWord}.{#if range === 'day'} <button type="button" class="link" onclick={() => (range = 'week')}>Show the last 7 days</button>{/if}</p>
              {/if}
            {:else}
              <p class="t-secondary quiet">{needle ? `No line in the ${windowWord} matches "${q.trim()}".` : `Nothing in the ${windowWord}.`}</p>
            {/if}
          {:else}<Skeleton lines={6} />{/if}
        </section>
      {/snippet}
      {#snippet side()}
        <section aria-labelledby="feed-h">
          <BlockHead id="feed-h" label="Live feed" meta={tape.lastSeq ? `event ${tape.lastSeq}` : ''} />
          <div class="feed"><SignalNote {signal} now={freshness.now} /></div>
        </section>
        <section aria-labelledby="read-h">
          <BlockHead id="read-h" label="Read marker" meta={`${unread} unread`} />
          <p class="t-body read">{markerAt ? `You last marked the log read ${clockOrDate(new Date(markerAt).toISOString(), freshness.now)} UTC.` : 'You have not marked the log read yet.'}</p>
          <p class="t-secondary muted">Home moves the marker after 5 seconds in view; lines after it carry the unread rule.</p>
          <button type="button" class="link t-secondary" disabled={markRead.isPending || unread === 0} onclick={() => markRead.mutate()}>{markRead.isPending ? 'Marking...' : 'Mark all read'}</button>
        </section>
        <section aria-labelledby="who-h">
          <BlockHead id="who-h" label="Who wrote it" meta="lines in this view" />
          {#if actors.length}<ActorBars rows={actors} />{:else}<p class="t-secondary quiet">No lines yet.</p>{/if}
        </section>
        {#if days.length > 1}
          <section aria-labelledby="days-h">
            <BlockHead id="days-h" label="Days" meta={`${days.length} in view`} />
            <ul class="days">{#each days as d (d)}<li class="t-secondary">{dayLabel(d, freshness.now)}</li>{/each}</ul>
          </section>
        {/if}
      {/snippet}
    </Columns>
    </div>
    </div>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}{/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Event" />{/snippet}
</Screen>

<style>
  .page { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); }
  .lead { display: grid; }
  .back { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .stepaside { display: none; }
  .k, .m { margin: 0; color: var(--fg-muted); }
  .bl { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); }
  .nums { display: flex; gap: var(--size-4); margin: 0; }
  .nums .bad { color: var(--fg-danger); }
  .ba { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--size-1); border-top: 1px solid var(--border-subtle); padding-top: var(--size-2); }
  .ba li { display: flex; justify-content: space-between; gap: var(--size-3); }
  .tools { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-3) var(--size-4); margin-top: var(--size-3); }
  .tools.sub { margin-top: var(--size-2); }
  .find { flex: 1 1 200px; min-width: 0; }
  .find input { width: 100%; min-height: 28px; padding: 0; border: 0; border-bottom: 1px solid var(--border); background: none; color: var(--fg); outline-offset: 2px; }
  .link { padding: 0; background: none; border: 0; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }
  .link:disabled { color: var(--fg-muted); text-decoration: none; }
  .quiet, .endline { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .feed { margin-top: var(--size-3); }
  .read { margin: var(--size-3) 0 var(--size-1); }
  .muted { margin: 0 0 var(--size-2); color: var(--fg-muted); }
  .days { margin: var(--size-3) 0 0; padding: 0; list-style: none; display: grid; gap: var(--size-1); }
</style>
