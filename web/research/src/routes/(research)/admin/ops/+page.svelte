<script lang="ts">
  /*
    System status (was Ops): the operator's diagnostics. Main: the last day's failures grouped by plain cause, each
    with its fix and the raw error behind a wrapped disclosure (the old page printed raw JSON and overflowed by
    1,279 px); then every job: running, the queue by state with bursts collapsed, and what finished today; then the
    override of which AI does each job, behind a disclosure. Side: the AI services with Use it now and Pause for 1
    hour, the stop control's whereabouts, and today's figures.
  */
  import { toast } from 'svelte-sonner';
  import { Screen, Lede, BlockHead, Columns, Skeleton, Inspector, ConfirmDialog } from '#lib/components';
  import Banner from '#lib/shell/Banner.svelte';
  import { freshness } from '#lib/shell/freshness.svelte';
  import { mandate } from '#lib/shell/mandate.svelte';
  import { formatUsd } from '#lib/money';
  import { ApiError, type ActivityService } from '#lib/api';
  import { useActivity, useRelease, usePause } from '#lib/screens/activity/query';
  import { useSignal } from '#lib/screens/activity/stream.svelte';
  import { nextPhrase, kindWord, capFirst } from '#lib/screens/activity/copy';
  import Signal from '#lib/screens/activity/Signal.svelte';
  import SignalNote from '#lib/screens/activity/SignalNote.svelte';
  import RunningStrip from '#lib/screens/activity/RunningStrip.svelte';
  import QueueBoard from '#lib/screens/activity/QueueBoard.svelte';
  import ServicePanel from '#lib/screens/activity/ServicePanel.svelte';
  import { jumpTo } from '#lib/nav/jump';
    import TodayFigures from '#lib/screens/activity/TodayFigures.svelte';
  import Stage, { type StageTab } from '#lib/screens/activity/Stage.svelte';
  import RailTool from '#lib/components/RailButton.svelte';
  import FailureLine from '#lib/screens/activity/FailureLine.svelte';
  import RawDisclosure from '#lib/screens/activity/RawDisclosure.svelte';
  import { clockOrDate } from '#lib/screens/activity/copy';

  const act = useActivity();
  const release = useRelease();
  const pause = usePause();
  const signal = useSignal();

  const a = $derived(act.data);
  const sig = $derived(signal.state === 'offline' ? 'live' : signal.state);
  const queued = $derived(a ? a.queue.waiting + a.queue.retrying + a.queue.queued : 0);
  const paused = $derived(a ? a.services.filter((s) => s.state !== 'usable') : []);
  const waitingWhy = $derived(paused.map((s) => `${s.name} ${s.state === 'no_key' ? 'has no key' : `is paused (${s.cause.toLowerCase()})`}`).join(' · '));
  const lede = $derived.by(() => {
    if (!a) return null;
    const n = a.failures.total;
    if (!n) return { figure: null, head: `Nothing failed in the ${a.failures.window}.`, detail: a.lede.detail };
    const top = a.failures.groups[0];
    return { figure: n, head: `${n === 1 ? 'failure' : 'failures'} in the ${a.failures.window}.`, detail: `Latest: ${top.sentence}. ${top.fix}`.trim() };
  });
  // The stage: one tab per failure cause, filtered by where it happened.
  let focus = $state(false);
  let source = $state<'all' | 'job' | 'session'>('all');
  let picked = $state<string | null>(null);
  const SOURCE_NEXT = { all: 'session', session: 'job', job: 'all' } as const;
  const SOURCE_WORD = { all: 'Jobs and AI sessions', session: 'Only AI sessions', job: 'Only jobs' } as const;
  const gkey = (g: { source: string; kind: string; cause: string }) => `${g.source}|${g.kind}|${g.cause}`;
  const groups = $derived((a?.failures.groups ?? []).filter((g) => source === 'all' || g.source === source));
  $effect(() => { if (groups.length && !groups.some((g) => gkey(g) === picked)) picked = gkey(groups[0]); });
  const gi = $derived(Math.max(0, groups.findIndex((g) => gkey(g) === picked)));
  const g = $derived(groups[gi]);
  const ftabs = $derived<StageTab[]>(groups.map((x) => ({ id: gkey(x), label: x.cause, sub: `${x.count} · last ${clockOrDate(x.last, freshness.now)}`, tone: 'bad' })));
  const fstep = $derived(groups.length ? { label: `cause ${gi + 1} of ${groups.length}`, canPrev: gi > 0, canNext: gi < groups.length - 1, prev: () => { picked = gkey(groups[Math.max(0, gi - 1)]); }, next: () => { picked = gkey(groups[Math.min(groups.length - 1, gi + 1)]); } } : null);
  const fcaption = $derived(g ? `${g.sentence}${g.count > 1 ? `, between ${clockOrDate(g.first, freshness.now)} and ${clockOrDate(g.last, freshness.now)}` : `, at ${clockOrDate(g.last, freshness.now)}`}.` : '');
  const doneRows = $derived(a ? Object.entries(a.today.done).sort((x, y) => y[1] - x[1]) : []);
  const cells = $derived([
    { label: 'Waiting', value: a ? queued : null, sub: a ? `${a.queue.waiting} for an AI service` : '' },
    { label: 'Running', value: a?.running.length ?? null, sub: 'AI sessions now' },
    { label: 'Failed today', value: a?.today.failed ?? null, sub: 'jobs since 00:00 UTC' },
    { label: 'AI sessions', value: a?.today.sessions ?? null, sub: 'billed today' },
  ]);

  // Use it now: rung 2, a dialog that names the service, why it is paused, and today's spend on it.
  let dialog = $state<ActivityService | null>(null);
  let dialogOpen = $state(false);
  let pending = $state<string | null>(null);
  function onrelease(p: string) { dialog = a?.services.find((s) => s.provider === p) ?? null; dialogOpen = !!dialog; }
  async function confirmRelease() { if (!dialog) return; await release.mutateAsync(dialog.provider); toast(`${dialog.name} is back on.`); }
  async function onpause(p: string) {
    pending = p;
    try { await pause.mutateAsync(p); toast(`${a?.services.find((s) => s.provider === p)?.name ?? p} is paused for 1 hour.`); }
    catch (e) { toast(`Could not pause it: ${(e as Error).message}.`); }
    finally { pending = null; }
  }

  const apiLine = (e: unknown) => `GET /api/activity returned ${e instanceof ApiError ? e.status : 'an error'}: ${(e as Error)?.message ?? 'no response'}.`;
  // The digest links a provider's name to /ops#provider-{name}: land on that row once the services have drawn.
  let landed = false;
  $effect(() => { if (!a || landed || !location.hash.startsWith('#provider-')) return; landed = true; jumpTo(location.hash.slice(1)); });
</script>

<Screen id="ops" title="System status" mastMeta={a ? `${a.failures.total} failures in 24 h` : undefined}>
  {#snippet decision()}
    {#if act.isError}
      <Banner kind="unavailable" heading="Mandate is not answering." text={apiLine(act.error)} action={{ label: 'Retry', onclick: () => act.refetch() }} />
    {/if}
    <div class="page">
      <div class="lead" class:stepaside={focus}>
          {#if lede}
            <Signal state={sig} fresh={signal.fresh}><Lede kicker="System status" figure={lede.figure} head={lede.head} detail={lede.detail} /></Signal>
          {:else if act.isPending}<Skeleton lines={2} />{/if}
          <SignalNote {signal} now={freshness.now} />
      </div>
      {#if a && a.failures.groups.length}
        <Stage id="ops" label="Failures" meta={`grouped by cause · ${a.failures.window}`} tabs={ftabs} bind:selected={picked} bind:focus tabsLabel="Failure causes, newest first"
          caption={fcaption} stepper={fstep} detailTitle={g ? g.cause : 'Details'} hint="Left and Right switch causes · [ and ] step · F to focus">
          {#snippet rail()}
            <RailTool label="Where" tip={`${SOURCE_WORD[source]}; press for ${SOURCE_WORD[SOURCE_NEXT[source]].toLowerCase()}`} glyph={source === 'session' ? 'activity' : source === 'job' ? 'square' : 'text'} pressed={source !== 'all'} onclick={() => (source = SOURCE_NEXT[source])} />
            <RailTool label="Focus" tip="Study the failure without the rest of the page" kbd="F" glyph="panel-left-close" pressed={focus} onclick={() => (focus = !focus)} />
          {/snippet}
          {#snippet stage()}
            <Signal state={sig} fresh={signal.fresh}>{#if g}<FailureLine {g} now={freshness.now} />{:else}<p class="t-secondary quiet">No failure matches the filter.</p>{/if}</Signal>
          {/snippet}
          {#snippet detail()}
            {#if g}
              <p class="t-label k">Cause</p>
              <h3 class="dc">{g.cause}</h3>
              {#if g.fix}<p class="fixl">{g.fix}</p>{/if}
              <dl class="facts">
                <div><dt class="t-label">Who</dt><dd>{g.count} {g.source === 'session' ? (g.count === 1 ? 'AI session' : 'AI sessions') : kindWord(g.kind, g.count)}</dd></div>
                <div><dt class="t-label">First</dt><dd class="t-data">{clockOrDate(g.first, freshness.now)} UTC</dd></div>
                <div><dt class="t-label">Last</dt><dd class="t-data">{clockOrDate(g.last, freshness.now)} UTC</dd></div>
                {#if g.subjects.length}<div><dt class="t-label">Hit</dt><dd>{g.subjects.join(', ')}</dd></div>{/if}
              </dl>
              <RawDisclosure label="Show the raw error" text={g.raw} code={g.code} />
            {/if}
          {/snippet}
        </Stage>
      {:else if a}
        <p class="t-secondary quiet">Nothing failed in the {a.failures.window}.</p>
      {/if}
    <div class:stepaside={focus}>
    <Columns>
      {#snippet main()}

        <section aria-labelledby="jobs-h">
          <BlockHead id="jobs-h" label="Jobs" meta={a ? `${a.running.length} running · ${queued} waiting` : ''} />
          {#if a}
            <h3 class="t-label sub">Running now</h3>
            <RunningStrip sessions={a.running} now={freshness.now} status={act.status} next={nextPhrase(a.next_expected, freshness.now)} signal={sig} ownHeading={false} />
            {#if queued}<QueueBoard groups={a.queue.groups} {waitingWhy} />{:else}<p class="t-secondary quiet">Nothing is queued.</p>{/if}
            <h3 class="t-label sub">Finished today</h3>
            {#if doneRows.length}
              <ul class="done" data-rows>
                {#each doneRows as [k, n] (k)}<li data-row><span class="name">{capFirst(kindWord(k, n))}</span><span class="t-data">{n}</span></li>{/each}
              </ul>
            {:else}<p class="t-secondary quiet">Nothing finished since 00:00 UTC.</p>{/if}
          {:else if act.isPending}<Skeleton lines={3} />{/if}
        </section>

        <section aria-labelledby="pol-h">
          <BlockHead id="pol-h" label="Which AI does each job" meta="set in Settings" />
          <p class="t-secondary quiet">The order, the models and their prices are set in Settings, where every change is checked before it saves and can be reverted. <a class="u" href="/research/platform/settings#policy">Open Which AI does each job</a></p>
        </section>
      {/snippet}
      {#snippet side()}
        <section aria-labelledby="svc-h">
          <BlockHead id="svc-h" label="AI services" meta={a ? `${a.services.length - paused.length} of ${a.services.length} usable` : ''} />
          {#if a}<ServicePanel services={a.services} now={freshness.now} actions {onrelease} {onpause} {pending} />{:else if act.isPending}<Skeleton lines={3} />{/if}
        </section>
        <section aria-labelledby="today-h">
          <BlockHead id="today-h" label="Now and today" meta="UTC day" />
          <TodayFigures {cells} />
        </section>
        <section aria-labelledby="stop-h">
          <BlockHead id="stop-h" label="Stop everything" meta={mandate.paused ? 'stopped' : 'running'} />
          <p class="t-secondary quiet">Stops every new job and every AI session at its next action. Prices and alerts keep running. The control is in the top bar{mandate.paused ? '; Resume starts the queue again' : ''}.</p>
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

{#if dialog}
  <ConfirmDialog bind:open={dialogOpen} key="release" kind="USE AI SERVICE" title={`Use ${dialog.name} now?`}
    body={`${dialog.sentence} If the next call fails it pauses again. ${formatUsd(dialog.spent_today)} spent on it today.`}
    backOut="Keep paused" confirm="Use it now" variant="neutral" pendingLabel="Starting..." onconfirm={confirmRelease} />
{/if}

<style>
  .page { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--size-8); }
  .lead { display: grid; gap: var(--size-2); }
  .stepaside { display: none; }
  .k { margin: 0; color: var(--fg-muted); }
  .dc { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); color: var(--fg-danger); overflow-wrap: anywhere; }
  .fixl { margin: 0; }
  .facts { display: grid; gap: var(--size-1); margin: 0; padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .facts div { display: grid; grid-template-columns: 56px minmax(0, 1fr); gap: var(--size-3); }
  .facts dt { color: var(--fg-muted); }
  .facts dd { margin: 0; overflow-wrap: anywhere; }
  .quiet { margin: var(--size-3) 0 0; color: var(--fg-muted); max-width: var(--layout-prose); }
  .sub { margin: var(--size-4) 0 0; color: var(--fg-muted); }
  .done { margin: var(--size-2) 0 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .done li { display: flex; justify-content: space-between; gap: var(--size-3); padding: var(--size-2) 0; border-bottom: 1px solid var(--border-subtle); }
  .name { font-weight: 500; }
</style>
