<script lang="ts">
  /*
    Queue (11 Oct 2026; the operator: "can there be a section on the website to see job queue, what's in queue, what's
    running, what's pending etc. I queued a run for NEAR, but no update yet."). Under Activity, beside Live, Activity
    log and System status. Everything here is the core's GET /api/queue, read in the worker's own claim order; the
    sentences are the core's and this page formats the clock and the money only.
    Masthead, then the lede (how long the line is and what goes next) beside why the line is in this order, the four
    figures, the stage (the job running now: who is on it, which AI, the time against the usual, the spend, the deep
    dive's steps), then the 8/4 split: Next up in claim order and Waiting with their reasons beside the last day's
    done and failed, counts by kind and the usual run times. Filters: kind, and only the jobs you queued.
    Actions, rung 1 (sent at once, Undo in the toast for 7 s, an inline line under the control when it fails): Move to
    front and Cancel. Try this step again on a failed row is the retry's own rung 2 confirm with its cost.
    Live: the event stream's job events refresh the board and it polls every 4 s while anything runs or waits; the
    elapsed time ticks with the shared one-second clock.
    docs/design/wireframes/queue.md has the audit, the flow and the wireframes.
  */
  import { toast } from 'svelte-sonner';
  import { Screen, Lede, BlockHead, Columns, Skeleton, Inspector, TileStrip, Empty } from '#lib/components';
  import Banner from '#lib/shell/Banner.svelte';
  import { freshness } from '#lib/shell/freshness.svelte';
  import { ApiError } from '#lib/api';
  import { useSignal } from '#lib/screens/activity/stream.svelte';
  import Signal from '#lib/screens/activity/Signal.svelte';
  import SignalNote from '#lib/screens/activity/SignalNote.svelte';
  import Stage, { type StageTab } from '#lib/screens/activity/Stage.svelte';
  import RailTool from '#lib/components/RailButton.svelte';
  import { elapsed, hhmm } from '#lib/screens/activity/copy';
  import { formatUsd } from '#lib/money';
  import { useQueue, useFront, useCancel, useQueueUndo } from '#lib/screens/queue/query';
  import type { QueueAnswer, QueueNext, QueueWaiting } from '#lib/screens/queue/api';
  import RunningJob from '#lib/screens/queue/RunningJob.svelte';
  import LineList from '#lib/screens/queue/LineList.svelte';
  import WaitList from '#lib/screens/queue/WaitList.svelte';
  import DoneList from '#lib/screens/queue/DoneList.svelte';
  import RowLinks from '#lib/screens/queue/RowLinks.svelte';

  const q = useQueue();
  const front = useFront();
  const cancel = useCancel();
  const undoer = useQueueUndo();
  const signal = useSignal();
  const sig = $derived(signal.state === 'offline' ? 'live' : signal.state);
  const b = $derived(q.data);

  // Filters: one kind, or every kind; and only the jobs you queued.
  let kind = $state<string>('all');
  let mine = $state(false);
  const keep = <T extends { kind: string; you_queued: boolean }>(r: T) => (kind === 'all' || r.kind === kind) && (!mine || r.you_queued);
  const kinds = $derived((b?.counts.by_kind ?? []).filter((k) => k.running + k.next + k.waiting + k.done + k.failed > 0));
  const next = $derived((b?.next ?? []).filter(keep));
  const waiting = $derived((b?.waiting ?? []).filter(keep));
  const recent = $derived((b?.recent ?? []).filter(keep));
  const filtered = $derived(kind !== 'all' || mine);
  const filterWord = $derived([kind === 'all' ? '' : (kinds.find((k) => k.kind === kind)?.word ?? kind).toLowerCase(), mine ? 'queued by you' : ''].filter(Boolean).join(', '));

  // The stage: one tab per running job (one worker: usually one).
  let selected = $state<string | null>(null);
  let focus = $state(false);
  // the picked job, or the first running one when nothing is picked (or the picked one has finished)
  const cur = $derived(b?.running.find((r) => r.id === selected) ?? b?.running[0] ?? null);
  const since = (iso: string) => elapsed(freshness.now - Date.parse(iso));
  const tabs = $derived<StageTab[]>((b?.running ?? []).map((r) => ({ id: r.id, label: r.subject || r.word, sub: `${r.word} · running ${since(r.started_at)}`, live: true })));

  const tiles = $derived(b ? [
    { label: 'Running', value: b.counts.running, sub: b.running[0] ? b.running[0].word.toLowerCase() : 'nothing now' },
    { label: 'In line', value: b.counts.next, sub: b.counts.yours ? `${b.counts.yours} queued by you` : 'none queued by you' },
    { label: 'Waiting', value: b.counts.waiting, sub: `${b.waiting.filter((w) => w.resolved).length} ready to run now` },
    { label: 'Last 24 hours', value: `${b.counts.done} done`, sub: `${b.counts.failed} failed · ${b.counts.cancelled} cancelled` },
  ] : []);

  // Actions, rung 1: pessimistic, Undo in the toast, an inline line under the control when the request fails.
  let pending = $state<string | null>(null);
  let acted = $state<string | null>(null);
  let errors = $state<Record<string, string>>({});
  let actedTimer: ReturnType<typeof setTimeout> | null = null;
  const words = (e: unknown) => ((e as Error)?.message ?? '').replace(/\.$/, '') || 'Mandate did not answer';
  function mark(id: string) {
    acted = id;
    if (actedTimer) clearTimeout(actedTimer);
    // only the operator's own act animates; a later move of the line is the system's and does not
    actedTimer = setTimeout(() => { acted = null; }, 1600);
  }
  function offerUndo(a: QueueAnswer, rtt: number) {
    const actionId = a.action_id;
    if (!actionId) { toast(a.message); return; }
    toast(a.message, {
      duration: Math.max(4000, (a.undo_ms ?? 7000) - rtt - 250),
      action: { label: 'Undo', onClick: () => {
        mark(a.job_id);
        undoer.mutate(actionId, {
          onSuccess: (u) => toast(u.message),
          onError: (e) => toast(e instanceof ApiError && e.status === 409 ? `Too late to undo. ${words(e)}.` : `Could not undo it: ${words(e)}.`),
        });
      } },
    });
  }
  async function act(kindOf: 'front' | 'cancel', id: string) {
    const key = `${kindOf}:${id}`;
    if (pending) return;
    pending = key;
    errors = Object.fromEntries(Object.entries(errors).filter(([k]) => k !== key));
    const t0 = performance.now();
    try {
      const a = await (kindOf === 'front' ? front : cancel).mutateAsync(id);
      mark(id);
      offerUndo(a, performance.now() - t0);
    } catch (e) {
      errors = { ...errors, [key]: kindOf === 'front' ? `Could not move it: ${words(e)}.` : `Could not cancel it: ${words(e)}.` };
    } finally {
      pending = null;
    }
  }
  const onfront = (r: QueueNext | QueueWaiting) => act('front', r.id);
  const oncancel = (r: QueueNext | QueueWaiting) => act('cancel', r.id);

  const apiLine = (e: unknown) => `GET /api/queue returned ${e instanceof ApiError ? e.status : 'an error'}: ${(e as Error)?.message ?? 'no response'}.`;
  const mast = $derived(b ? `${b.counts.running} running · ${b.counts.next} in line · ${b.counts.waiting} waiting` : undefined);
</script>

<Screen id="queue" title="Queue" mastMeta={mast}>
  {#snippet decision()}
    <div class="page">
      {#if q.isError}
        <Banner kind="unavailable" heading="Mandate is not answering." text={apiLine(q.error)} action={{ label: 'Retry', onclick: () => q.refetch() }} />
      {/if}
      <div class="lead" class:stepaside={focus}>
        <div class="lmain">
          {#if b}
            <Signal state={sig} fresh={signal.fresh}><Lede kicker="The line" figure={b.next_total} head={b.head} detail={b.detail} /></Signal>
            {#if b.blocked}<p class="blocked" role="status">{b.blocked}</p>{/if}
          {:else if q.isPending}<Skeleton lines={2} />{/if}
          <SignalNote {signal} now={freshness.now} />
        </div>
        <section class="order" aria-labelledby="order-h">
          <BlockHead id="order-h" label="Why this order" meta={b ? (b.order.lanes === 1 ? 'one worker' : `${b.order.lanes} workers`) : ''} />
          {#if b}
            <p class="t-body os">{b.order.sentence}</p>
            <details class="rules">
              <summary class="t-secondary">The rules, in order</summary>
              <ol>{#each b.order.rules as r, i (i)}<li class="t-secondary">{r}</li>{/each}</ol>
            </details>
          {/if}
        </section>
      </div>

      {#if b}<div class:stepaside={focus}><TileStrip tiles={tiles} /></div>{/if}

      {#if b}
        <Stage id="queue" label="Running now" meta={b.running.length ? `${b.running.length} running · one job at a time` : 'nothing running'} {tabs} bind:selected bind:focus
          tabsLabel="Jobs running now" caption={cur?.sentence} detailTitle={cur ? cur.title : 'Details'} hint="F to focus · Left and Right switch jobs when more than one runs">
          {#snippet rail()}
            <RailTool label="Focus" tip="Study the running job without the rest of the page" kbd="F" glyph="panel-left-close" pressed={focus} onclick={() => (focus = !focus)} />
          {/snippet}
          {#snippet stage()}
            <Signal state={sig} fresh={signal.fresh}>
              {#if cur}
                <RunningJob job={cur} now={freshness.now} />
              {:else}
                <div class="idle"><Empty status="success" count={0} type="first-use" screen="queue.running" heading="Nothing is running." line={b.detail} replacesHeading /></div>
              {/if}
            </Signal>
          {/snippet}
          {#snippet detail()}
            {#if cur}
              <p class="t-label k">{cur.word}</p>
              <dl class="facts">
                <div><dt class="t-label">Started</dt><dd class="t-data" data-mask>{hhmm(cur.started_at)} UTC</dd></div>
                <div><dt class="t-label">Running</dt><dd class="t-data" data-mask>{since(cur.started_at)}</dd></div>
                <div><dt class="t-label">Usually</dt><dd>{elapsed(cur.typical_s * 1000)}</dd></div>
                {#if cur.model}<div><dt class="t-label">AI</dt><dd>{cur.model}</dd></div>{/if}
                <div><dt class="t-label">Spent</dt><dd class="t-data">{cur.unpriced && Number(cur.cost_usd) === 0 ? 'no price yet' : formatUsd(cur.cost_usd)}</dd></div>
                <div><dt class="t-label">Queued</dt><dd>{cur.by}</dd></div>
              </dl>
              <RowLinks links={cur.links} />
            {:else}<p class="t-secondary quiet">Nothing is running.</p>{/if}
          {/snippet}
        </Stage>
      {:else if q.isPending}<Skeleton lines={6} />{/if}

      <div class:stepaside={focus}>
        <Columns>
          {#snippet main()}
            <div class="filters" role="group" aria-label="Show">
              <button type="button" class="chip" aria-pressed={kind === 'all'} onclick={() => (kind = 'all')}>All kinds</button>
              {#each kinds as k (k.kind)}
                <button type="button" class="chip" aria-pressed={kind === k.kind} onclick={() => (kind = kind === k.kind ? 'all' : k.kind)}>{k.word} <span class="t-data n">{k.running + k.next + k.waiting}</span></button>
              {/each}
              <button type="button" class="chip mine" aria-pressed={mine} onclick={() => (mine = !mine)}>Queued by you</button>
            </div>

            <section aria-labelledby="next-h" aria-busy={q.isPending ? 'true' : undefined}>
              <BlockHead id="next-h" label="Next up" meta={b ? `${filtered ? `${next.length} of ` : ''}${b.next_total} in line · in claim order` : ''} />
              {#if b}
                {#if next.length}
                  <LineList rows={next} total={filtered ? next.length : b.next_total} {acted} {pending} {errors} {onfront} {oncancel} />
                {:else}
                  <p class="t-secondary quiet">{filtered ? `Nothing in line matches ${filterWord}.` : 'Nothing is in line.'}</p>
                {/if}
              {:else if q.isPending}<Skeleton lines={4} height="var(--row-decision)" />{/if}
            </section>

            <section aria-labelledby="wait-h">
              <BlockHead id="wait-h" label="Waiting" meta={b ? `${filtered ? `${waiting.length} of ` : ''}${b.waiting_total} · not due yet` : ''} />
              {#if b}
                {#if waiting.length}
                  <WaitList rows={waiting} total={filtered ? waiting.length : b.waiting_total} {acted} {pending} {errors} {onfront} {oncancel} />
                {:else}
                  <p class="t-secondary quiet">{filtered ? `Nothing waiting matches ${filterWord}.` : 'Nothing is waiting on an AI service or a later start.'}</p>
                {/if}
              {/if}
            </section>
          {/snippet}
          {#snippet side()}
            <section aria-labelledby="done-h">
              <BlockHead id="done-h" label="Recently done and failed" meta="last 24 hours" />
              {#if b}
                {#if recent.length}<DoneList rows={recent} now={freshness.now} />{:else}<p class="t-secondary quiet">{filtered ? `Nothing in the last 24 hours matches ${filterWord}.` : 'Nothing finished in the last 24 hours.'}</p>{/if}
              {/if}
            </section>
            <section aria-labelledby="kind-h">
              <BlockHead id="kind-h" label="By kind" meta="running, in line, waiting" />
              {#if b}
                {#if kinds.length}
                  <table class="kinds">
                    <caption class="sr-only">Jobs by kind: running, in line, waiting, and done and failed in the last 24 hours</caption>
                    <thead><tr><th scope="col" class="t-label">Kind</th><th scope="col" class="t-label num">Run</th><th scope="col" class="t-label num">Line</th><th scope="col" class="t-label num">Wait</th><th scope="col" class="t-label num">24 h</th></tr></thead>
                    <tbody>
                      {#each kinds as k (k.kind)}
                        <tr><th scope="row">{k.word}</th><td class="t-data num">{k.running}</td><td class="t-data num">{k.next}</td><td class="t-data num">{k.waiting}</td><td class="t-data num">{k.done + k.failed}</td></tr>
                      {/each}
                    </tbody>
                  </table>
                {:else}<p class="t-secondary quiet">No jobs in the last 24 hours.</p>{/if}
              {/if}
            </section>
            <section aria-labelledby="typ-h">
              <BlockHead id="typ-h" label="Usual run time" meta="the estimates use these" />
              {#if b}
                <ul class="typ">
                  {#each b.typical.filter((t) => kinds.some((k) => k.kind === t.kind)) as t (t.kind)}
                    <li><span>{t.word}</span><span class="t-data">{elapsed(t.seconds * 1000)}</span><span class="t-secondary s">{t.default ? 'a first guess' : `last ${t.samples}`}</span></li>
                  {/each}
                </ul>
                <p class="t-secondary quiet">Estimates add these up in claim order, so they are rough; a job that waits on an AI service moves them.</p>
              {/if}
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
  .page { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); }
  .lead { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-6); }
  @media (width >= 1024px) { .lead { grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); gap: 0 var(--size-12); align-items: start; } }
  .lmain { display: grid; gap: var(--size-2); }
  .blocked { margin: 0; padding: var(--size-2) var(--size-3); border-left: 3px solid var(--fg-warning); color: var(--fg); background: var(--bg-warning-subtle); }
  .order { display: grid; gap: var(--size-2); }
  .os { margin: var(--size-2) 0 0; max-width: var(--layout-prose); }
  .rules summary { cursor: pointer; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
  .rules ol { margin: var(--size-2) 0 0; padding-left: var(--size-5); display: grid; gap: var(--size-1); }
  .rules li { color: var(--fg-muted); }
  .stepaside { display: none; }
  .idle { padding: var(--size-4); border: 1px dashed var(--border); border-radius: var(--radius-lg); }
  .k { margin: 0; color: var(--fg-muted); }
  .facts { display: grid; gap: var(--size-1); margin: 0; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .facts div { display: grid; grid-template-columns: 72px minmax(0, 1fr); gap: var(--size-3); }
  .facts dt { color: var(--fg-muted); }
  .facts dd { margin: 0; overflow-wrap: anywhere; }
  .quiet { margin: var(--size-3) 0 0; color: var(--fg-muted); max-width: var(--layout-prose); }
  .filters { display: flex; flex-wrap: wrap; gap: var(--size-2); margin-bottom: var(--size-6); }
  .chip { position: relative; display: inline-flex; align-items: center; gap: var(--size-2); min-height: 32px; padding: 0 var(--size-3); border: 1px solid var(--border); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--fg); cursor: pointer; }
  .chip::after { content: ""; position: absolute; inset: 0; border-radius: inherit; background: var(--fg); opacity: 0; pointer-events: none; }
  @media (hover: hover) { .chip:hover::after { opacity: var(--layer-hover); } }
  .chip[aria-pressed="true"] { border-color: var(--fg); background: var(--fg); color: var(--bg-app); }
  .chip .n { color: inherit; opacity: 0.8; }
  .chip.mine { margin-left: auto; }
  @media (width < 640px) { .chip.mine { margin-left: 0; } }
  section + section { margin-top: var(--size-8); }
  .kinds { width: 100%; margin-top: var(--size-2); border-collapse: collapse; }
  .kinds th, .kinds td { padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); text-align: left; font-weight: 400; }
  .kinds thead th { color: var(--fg-muted); }
  .kinds .num { text-align: right; padding-left: var(--size-2); }
  .typ { margin: var(--size-2) 0 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .typ li { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--size-3); padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .typ .s { grid-column: 1 / -1; color: var(--fg-muted); }
</style>
