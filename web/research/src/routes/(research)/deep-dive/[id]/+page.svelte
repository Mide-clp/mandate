<script lang="ts">
  import { crumbsFor } from '#lib/nav/screens';
  import { who } from '#lib/mandate/me.svelte';
  import { rise } from '#lib/screens/detail/rise';
  /*
    The Deep dive page: one multi-role research job, laid out like a CI run. Header: the asset's deep dive with its
    state and timing, and a way back to the asset. Then the lede (roles done, the outcome in one sentence, the money,
    time and objections) over the role strip, where each role's segment inks in as it finishes. Main column: every AI
    session with its status, steps, actions, claims, time and cost (each links to its transcript), the devil's
    advocate's objections, and the final review. Side column: the timeline, what it spent against the budget, and the
    instructions version each role ran. A deep dive that stopped (or finished with a researcher that never did) gets
    Try this step again under the lede: why it stopped, and the smallest step that redoes it, after a confirm.
  */
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { Screen, PageHeader, BlockHead, Columns, Skeleton, Lede, type Action } from '#lib/components';
  import Banner from '#lib/shell/Banner.svelte';
  import { ApiError } from '#lib/api';
  import { useBundle, useSubject, useBundles } from '#lib/screens/detail/query';
  import { steps, sessions, headline, timeline, plan, caption as captionOf, stageOf, shortName, longName, benchmarkOf } from '#lib/screens/detail/bundle';
  import { when, clock, duration, span, errorPlain, scoreText, callSentence, chanceText, plural } from '#lib/screens/detail/copy';
  import { MediaQuery } from 'svelte/reactivity';
  import { theme } from '#lib/theme.svelte';
  import { stageNav } from '#lib/screens/detail/nav.svelte';
  import { icons } from '#lib/screens/detail/icons';
  import StageFrame from '#lib/screens/detail/StageFrame.svelte';
  import StageTabs from '#lib/screens/detail/StageTabs.svelte';
  import RailButton from '#lib/components/RailButton.svelte';
  import TurnPill from '#lib/screens/detail/TurnPill.svelte';
  import BundleStage from '#lib/screens/detail/BundleStage.svelte';
  import RolePanel from '#lib/screens/detail/RolePanel.svelte';
  import SessionList from '#lib/screens/detail/SessionList.svelte';
  import Objections from '#lib/screens/detail/Objections.svelte';
  import SpendLine from '#lib/screens/detail/SpendLine.svelte';
  import RowList, { type Row } from '#lib/screens/detail/RowList.svelte';
  import RetryStep from '#lib/screens/retry/RetryStep.svelte';

  const id = $derived(page.params.id ?? '');
  const q = useBundle(() => id);
  const d = $derived(q.data ?? null);
  const subjectId = $derived(d?.bundle.subject_id ?? '');
  const subj = useSubject(() => subjectId);
  const subject = $derived(subj.data?.subject?.name ?? subj.data?.subject?.identifier ?? (subjectId ? (who.admin ? 'this asset' : 'this coin') : who.admin ? 'no asset' : 'this coin'));
  const title = $derived(d ? `${subj.data?.subject ? subject : 'Deep dive'}${subj.data?.subject ? ' deep dive' : ''}` : 'Deep dive');
  const ADMIN_STATE: Record<string, string> = { done: 'Finished', failed: 'Stopped', running: 'Running', waiting: 'Waiting', queued: 'Queued' };
  const PLAIN_STATE: Record<string, string> = { done: 'Finished', failed: 'Did not finish', running: 'In progress', waiting: 'On hold', queued: 'Not started yet' };
  const stateWord = (s: string) => (who.admin ? ADMIN_STATE[s] ?? s : PLAIN_STATE[s] ?? 'In progress');
  const meta = $derived(d ? [stateWord(d.bundle.status), `started ${when(d.bundle.started_at)}`, d.bundle.finished_at && who.admin ? `ran ${duration(span(d.bundle.started_at, d.bundle.finished_at))}` : null, who.admin ? `#${d.bundle.id.slice(0, 8)}` : null].filter(Boolean).join(' · ') : '');
  const actions = $derived<Action[]>(subjectId ? [{ label: "Open the coin's research", onclick: () => goto(`/research/coin/${subjectId}`) }] : []);
  const lede = $derived(d ? headline(d, subject) : null);
  const strip = $derived(d ? steps(d) : []);
  const rows = $derived(d ? sessions(d) : []);
  // a step done in code (a stock's technicals) costs nothing: it is not an unpriced AI session
  const unpriced = $derived(d ? d.runs.filter((r) => r.cost_usd === null && r.by !== 'code' && r.provider !== 'code' && (r.status === 'done' || r.status === 'failed')).length : 0);
  const events = $derived<Row[]>(d ? timeline(d).map((e) => ({ key: e.key, name: e.name, line: e.line, figure: e.when })) : []);
  // the instructions of the roles this bundle's kind runs (the bundle records every agent's version)
  const versions = $derived.by<Row[]>(() => {
    if (!d?.bundle.versions) return [];
    const agents = d.plan?.length ? new Map(d.plan.filter((p) => p.agent).map((p) => [p.agent, p.role])) : null;
    return Object.entries(d.bundle.versions).filter(([k]) => !agents || agents.has(k))
      .map(([k, v]) => ({ key: k, name: shortName(d, agents?.get(k) ?? k), figure: v.replace(/^[a-z_]+-/, '') }));
  });
  const review = $derived.by(() => {
    if (!d) return null;
    if (d.report) return { kind: 'report' as const, r: d.report };
    const synth = d.runs.filter((r) => stageOf(d, r) === 'review').at(-1);
    const e = errorPlain(synth?.error ?? d.bundle.error);
    const going = d.bundle.status === 'running' || d.bundle.status === 'waiting' || d.bundle.status === 'queued';
    if (!who.admin) return { kind: 'none' as const, line: going ? 'The summary comes after the case against is argued.' : e?.line ?? 'No summary was written.', code: null };
    return { kind: 'none' as const, line: e?.line ?? (d.bundle.status === 'running' || d.bundle.status === 'waiting' ? 'The final review runs after the devil\'s advocate.' : 'No final review was written.'), code: e?.code ?? null };
  });
  // The stage: deep dives on the same asset as tabs, the selected role's panel beside the flow.
  const all = useBundles();
  const desk = new MediaQuery('(width >= 1024px)', true);
  const siblings = $derived((all.data ?? []).filter((b) => subjectId && b.subject_id === subjectId).sort((a, b) => Date.parse(a.started_at) - Date.parse(b.started_at)));
  const tabItems = $derived(siblings.map((b) => ({ key: b.id, name: `${when(b.started_at, false)}, ${clock(b.started_at)}`, sub: who.admin ? `${stateWord(b.status)} · ${plural(b.runs, 'session')}` : stateWord(b.status) })));
  function selectDive(key: string, dir: number) { stageNav.dir = dir; goto(`/research/deep-dive/${key}`, { reset: false }); }
  let focus = $state(false);
  let flow = $state<ReturnType<typeof BundleStage> | null>(null);
  let role = $state('');
  let roleDir = $state(1);
  let shownBundle = '';
  const pick = (st: typeof strip) => (st.find((x) => x.state === 'failed') ?? st.find((x) => x.state === 'running') ?? [...st].reverse().find((x) => x.state === 'done') ?? st[0])?.role ?? '';
  $effect(() => { const st = strip; if (d && (!role || !st.some((x) => x.role === role) || d.bundle.id !== shownBundle)) { shownBundle = d.bundle.id; role = pick(st); } });
  const sel = $derived(strip.find((x) => x.role === role) ?? null);
  const tries = $derived(rows.filter((r) => (r.role ?? 'researcher') === role));
  const roleAt = $derived(strip.findIndex((x) => x.role === role));
  // the counts under the flow: every researcher of this bundle's kind (a stock's equity ones too)
  const caption = $derived(d ? captionOf(d) : '');
  // Try this step again: on a deep dive that stopped, or one that finished with a researcher that never did.
  const researchers = $derived(d ? plan(d).filter((p) => p.stage === 'research' && p.by === 'ai').map((p) => p.role) : []);
  const partial = $derived(d ? researchers.some((r) => d.runs.some((x) => x.role === r && x.status === 'failed') && !d.runs.some((x) => x.role === r && x.status === 'done')) : false);
  const retryShown = $derived(d && who.admin ? d.bundle.status === 'failed' || d.bundle.status === 'queued' || (d.bundle.status === 'done' && partial) : false);
  const apiLine = (e: unknown) => (who.admin ? `GET /api/bundles/${id} returned ${e instanceof ApiError ? e.status : 'an error'}: ${(e as Error)?.message ?? 'no response'}.` : 'Try again in a minute.');
</script>

<Screen id="bundle" {title} masthead={false}>
  {#snippet header()}
    {#if d}
      <PageHeader {title} crumbs={who.admin ? crumbsFor('bundle', title) : []} meta={desk.current ? meta : [stateWord(d.bundle.status), when(d.bundle.started_at)].join(' · ')} {actions} />
    {:else if q.isError}
      <Banner kind="unavailable" heading="Mandate could not load this deep dive." text={apiLine(q.error)} action={{ label: 'Retry', onclick: () => q.refetch() }} />
    {:else}
      <Skeleton lines={2} />
    {/if}
  {/snippet}

  {#snippet decision()}
    {#if d && lede}
      <section data-block="lede" aria-label="Deep dive">
        <Lede kicker={lede.kicker} figure={lede.figure} head={lede.head} detail={lede.detail} />
      </section>
      {#if retryShown}<RetryStep target="bundle" id={d.bundle.id} />{/if}
      <StageFrame screen="bundle" hint={who.admin ? 'Pick a researcher · Left and Right to move · F to focus' : 'Pick a researcher · Left and Right to move'} {caption} bind:focus panelLabel={sel ? `${sel.label} details` : who.admin ? 'Analyst details' : 'Researcher details'}>
        {#snippet tabs()}
          {#if tabItems.length > 1}<StageTabs items={tabItems} selected={d.bundle.id} label={`Deep dives on ${subject}`} onselect={selectDive} />{/if}
        {/snippet}
        {#snippet stage()}
          <BundleStage bind:this={flow} steps={strip} bind:selected={role} onselect={(_r, dir) => (roleDir = dir)} />
        {/snippet}
        {#snippet rail()}
          <RailButton label={who.admin ? 'Focus on the flow' : 'Show the researchers only'} icon={icons.focus} pressed={focus} onclick={() => (focus = !focus)} />
          <RailButton label={theme.resolved === 'night' ? 'Day light' : 'Dusk light'} icon={icons.light} pressed={theme.resolved === 'night'} onclick={() => theme.toggle()} />
          {#if tries.length && who.admin}<RailButton label="Close look: read the steps" icon={icons.look} onclick={() => goto(`/research/admin/runs/${tries.at(-1)?.id}`)} />{/if}
        {/snippet}
        {#snippet pill()}
          <TurnPill label={who.admin ? 'Roles' : 'Researchers'} back={{ label: who.admin ? 'Previous role' : 'Previous researcher', icon: icons.prev, onclick: () => flow?.step(-1) }}
            middle={{ label: who.admin ? 'Selected role' : 'Selected researcher', text: `${roleAt + 1} of ${strip.length}` }}
            forward={{ label: who.admin ? 'Next role' : 'Next researcher', icon: icons.next, onclick: () => flow?.step(1) }} />
        {/snippet}
        {#snippet panel()}
          {#if sel}<RolePanel role={longName(d, sel.role)} roleKey={`${d.bundle.id}:${sel.role}`} dir={roleDir} word={sel.word} {tries} line={sel.line} />{/if}
        {/snippet}
      </StageFrame>
    {/if}
  {/snippet}

  {#snippet list()}
    {#if d}
      <Columns>
        {#snippet main()}
          <section aria-labelledby="ses-h" data-block="sessions" data-primary {@attach rise(1)}>
            <BlockHead id="ses-h" label={who.admin ? 'AI sessions' : 'Who researched it'} meta={who.admin ? `${plural(d.runs.length, 'session')} · open one to read its steps` : rows.length ? plural(rows.length, 'researcher') : ''} />
            {#if rows.length}<SessionList {rows} />{:else}<p class="t-secondary muted">{who.admin ? 'No AI session started; the deep dive stopped before any role ran.' : 'This research stopped before any researcher began.'}</p>{/if}
          </section>
          <section aria-labelledby="obj-h" data-block="objections" {@attach rise(2)}>
            <BlockHead id="obj-h" label="The case against" meta={d.attacks.length ? plural(d.attacks.length, 'objection') : ''} />
            {#if d.attacks.length}<Objections attacks={d.attacks} />{:else}<p class="t-secondary muted">{#if who.admin}No objections recorded{d.runs.some((r) => stageOf(d, r) === 'challenge') ? '.' : '; the devil\'s advocate did not run.'}{:else}No objections were raised.{/if}</p>{/if}
          </section>
          <section aria-labelledby="rev-h" data-block="review" {@attach rise(3)}>
            <BlockHead id="rev-h" label={who.admin ? 'Final review' : 'Summary'} meta={review?.kind === 'report' ? `evidence strength ${scoreText(review.r.score_total)} of 100` : (review?.code ?? '')} />
            {#if review?.kind === 'report'}
              <p class="t-body">{review.r.summary ?? (who.admin ? 'The final review wrote no summary.' : 'No summary was written.')}</p>
              <p class="t-secondary muted">{callSentence(review.r.direction, review.r.horizon_days, benchmarkOf(d))} Confidence {chanceText(review.r.confidence)}.</p>
            {:else if review}
              <p class="t-body">{review.line}</p>
            {/if}
          </section>
        {/snippet}
        {#snippet side()}
          <section aria-labelledby="tl-h" {@attach rise(0)}>
            <BlockHead id="tl-h" label="Timeline" meta="UTC" />
            <RowList rows={events} ordered />
          </section>
          {#if who.admin}
          <section aria-labelledby="sp-h" {@attach rise(1)}>
            <BlockHead id="sp-h" label="Spent" meta="our count" />
            <SpendLine spent={d.bundle.cost_usd} budget={d.bundle.budget_usd} {unpriced} />
          </section>
          {/if}
          {#if versions.length && who.admin}
            <section aria-labelledby="ver-h" {@attach rise(2)}>
              <BlockHead id="ver-h" label="Instructions used" meta="version per role" />
              <RowList rows={versions} />
            </section>
          {/if}
        {/snippet}
      </Columns>
    {:else if q.isPending}
      <Skeleton lines={8} />
    {/if}
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet inspector()}{/snippet}
</Screen>
