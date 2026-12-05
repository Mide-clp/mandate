<script lang="ts">
  import { crumbsFor } from '#lib/nav/screens';
  import { rise } from '#lib/screens/detail/rise';
  /*
    The AI session page: one AI working on one part of the research. Header: the role, the asset, the model and when,
    with ways back to its deep dive and its asset. Then the lede (how it ended, in one sentence), the running figures
    (steps, actions, claims, cost; each changed figure gets the highlighter pass) and the transcript at full width:
    every action it took as a step that opens to show what it sent, then the claims it recorded and how it ended.
    Below: the claims as a list beside the session's facts and its result as data. A session that stopped gets Try
    this step again under the lede: why it stopped and the step that redoes it (a final review, a researcher, a scout).
  */
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { Screen, PageHeader, BlockHead, Columns, Skeleton, Lede, type Action } from '#lib/components';
  import Banner from '#lib/shell/Banner.svelte';
  import { ApiError } from '#lib/api';
  import { useRun, useRunLedger, useSubject, useBundle } from '#lib/screens/detail/query';
  import { MediaQuery } from 'svelte/reactivity';
  import { theme } from '#lib/theme.svelte';
  import { stageNav } from '#lib/screens/detail/nav.svelte';
  import { icons } from '#lib/screens/detail/icons';
  import { sessions } from '#lib/screens/detail/bundle';
  import { summary as stepSummary } from '#lib/screens/detail/run';
  import StageFrame from '#lib/screens/detail/StageFrame.svelte';
  import StageTabs from '#lib/screens/detail/StageTabs.svelte';
  import RailButton from '#lib/components/RailButton.svelte';
  import TurnPill from '#lib/screens/detail/TurnPill.svelte';
  import StepPanel from '#lib/screens/detail/StepPanel.svelte';
  import { lines, headline, costOf, estimateOf } from '#lib/screens/detail/run';
  import { roleWord, roleShortWord, roleOf, providerWord, when, duration, span, plural, stanceOf, weightOf, clockS } from '#lib/screens/detail/copy';
  import { formatUsd } from '#lib/money';
  import { streamWatch } from '#lib/screens/detail/stream.svelte';
  import Terminal from '#lib/screens/detail/Terminal.svelte';
  import Counters from '#lib/screens/detail/Counters.svelte';
  import EvidenceList from '#lib/screens/detail/EvidenceList.svelte';
  import RowList, { type Row } from '#lib/screens/detail/RowList.svelte';
  import RetryStep from '#lib/screens/retry/RetryStep.svelte';
  import { RUN_STATUS } from '#lib/copy/runs';

  const id = $derived(page.params.id ?? '');
  const q = useRun(() => id);
  const d = $derived(q.data ?? null);
  const running = $derived(d?.run.status === 'running');
  const ledger = useRunLedger(() => id, () => running);
  const first = $derived(ledger.data?.rows?.[0] ?? null);
  const subjectId = $derived(first?.subject_id ?? '');
  const bundleId = $derived(first?.bundle_id ?? null);
  const subj = useSubject(() => subjectId);
  const subject = $derived(subj.data?.subject?.name ?? subj.data?.subject?.identifier ?? null);
  const role = $derived(first?.kind && first.kind !== 'other' ? first.kind : roleOf(d?.run.prompt_version));
  const provider = $derived(first?.provider ?? (/deepseek/i.test(d?.run.model ?? '') ? 'deepseek' : /claude/i.test(d?.run.model ?? '') ? 'anthropic' : /gemini/i.test(d?.run.model ?? '') ? 'google' : null));
  const title = $derived(roleWord(role));
  const stream = streamWatch();

  const cost = $derived(costOf(d ?? undefined, ledger.data));
  const estimate = $derived(cost === null ? estimateOf(ledger.data) : null);
  const statusWord = RUN_STATUS;
  const meta = $derived(d ? [subject, d.run.model, provider ? providerWord(provider) : null, `started ${when(d.run.started_at)}`, `#${d.run.id.slice(0, 8)}`].filter(Boolean).join(' · ') : '');
  const actions = $derived<Action[]>([
    ...(bundleId ? [{ label: 'Open the deep dive', onclick: () => goto(`/research/deep-dive/${bundleId}`) }] : []),
    ...(subjectId ? [{ label: 'Open the asset', onclick: () => goto(`/research/coin/${subjectId}`) }] : []),
  ]);
  const term = $derived(d ? lines(d, cost) : []);
  const lede = $derived(d ? headline(d, cost) : null);
  const counters = $derived(d ? [
    { label: 'Steps', value: d.run.turns ?? 0, sub: running ? 'so far' : 'turns the AI took' },
    { label: 'Actions', value: d.tool_calls.length, sub: d.tool_calls.length ? `last at ${clockS(d.tool_calls.at(-1)!.ts)} UTC` : 'none taken' },
    { label: 'Claims', value: d.evidence.length, sub: `${d.evidence.filter((e) => stanceOf(e) === 'for').length} for, ${d.evidence.filter((e) => stanceOf(e) === 'against').length} against` },
    { label: 'Cost', cost, sub: cost !== null ? 'our count, priced per call' : estimate ? `about ${formatUsd(estimate)} by the AI's own estimate` : ledger.data?.calls === 0 ? 'no calls billed' : 'no price recorded' },
  ] : []);
  const claimRows = $derived((d?.evidence ?? []).map((e, k) => ({ k, stance: stanceOf(e), claim: e.claim, component: null, reliability: e.reliability, weight: weightOf(e.reliability), url: e.source_url, excerpt: e.excerpt })).sort((a, b) => b.weight - a.weight));
  const facts = $derived<Row[]>(d ? [
    { key: 'status', name: statusWord[d.run.status] ?? d.run.status, line: d.run.finished_at ? `${when(d.run.started_at)} to ${when(d.run.finished_at)}, ${duration(span(d.run.started_at, d.run.finished_at))}` : `since ${when(d.run.started_at)}` },
    { key: 'model', name: d.run.model ?? 'No model recorded', line: [provider ? providerWord(provider) : null, first?.rate_tier ?? null].filter(Boolean).join(' · ') || 'AI service not recorded' },
    { key: 'ver', name: 'Instructions', line: d.run.prompt_version ?? 'no version recorded', figure: undefined },
    ...(ledger.data && ledger.data.calls === 0 ? [{ key: 'ledger', name: 'No calls in the cost ledger', line: 'Nothing was billed for this session' }] : []),
    ...(ledger.data && ledger.data.calls > 0 ? [{ key: 'ledger', name: plural(ledger.data.calls, 'priced call', 'calls'), line: ledger.data.unpriced_calls ? `${plural(ledger.data.unpriced_calls, 'call')} not priced yet${first?.unpriced_reason === 'sdk_estimate_only' ? ': only the AI\'s own estimate was kept' : ''}` : 'every call priced at the day\'s price' }] : []),
    ...(subjectId && subject ? [{ key: 'subj', name: subject, line: 'The asset this session researched', href: `/research/coin/${subjectId}` }] : []),
    ...(bundleId ? [{ key: 'bundle', name: `Deep dive #${bundleId.slice(0, 8)}`, line: 'Every role of this research', href: `/research/deep-dive/${bundleId}` }] : []),
  ] : []);
  const result = $derived(d?.run.report ? JSON.stringify(d.run.report, null, 2) : null);
  let showResult = $state(false);
  // The stage: sibling sessions of the same deep dive as tabs, the selected step's panel beside the transcript.
  const desk = new MediaQuery('(width >= 1024px)', true);
  const bundle = useBundle(() => bundleId ?? '');
  const sibs = $derived(bundle.data && bundle.data.bundle.id === bundleId ? sessions(bundle.data) : []);
  const tabItems = $derived(sibs.map((r) => ({ key: r.id, name: `${roleShortWord(r.role)}${r.try > 1 ? ` · try ${r.try}` : ''}`, sub: `${statusWord[r.status] ?? r.status} · ${r.took}` })));
  function selectRun(key: string, dir: number) { stageNav.dir = dir; goto(`/research/admin/runs/${key}`, { reset: false }); }
  let focus = $state(false);
  let follow = $state(true);
  let full = $state(false);
  let selected = $state<string | null>(null);
  let shownRun = '';
  let stepDir = $state(1);
  let termEl = $state<ReturnType<typeof Terminal> | null>(null);
  $effect(() => { if (d && d.run.id !== shownRun) { shownRun = d.run.id; selected = d.tool_calls[0] ? `t${d.tool_calls[0].id}` : null; full = false; } });
  $effect(() => { if (running && follow && d?.tool_calls.length) selected = `t${d.tool_calls.at(-1)!.id}`; });
  const stepIndex = $derived(d ? d.tool_calls.findIndex((c) => `t${c.id}` === selected) : -1);
  const call = $derived(d && stepIndex >= 0 ? d.tool_calls[stepIndex] : null);
  let lastIndex = 0;
  $effect(() => { const i = stepIndex; stepDir = i >= lastIndex ? 1 : -1; lastIndex = i; });
  const ending = $derived(term.at(-1)?.key === 'end' ? term.at(-1)!.text.replace(/^[>!] /, '') : running ? 'Still working.' : 'No ending recorded.');
  const caption = $derived.by(() => {
    if (!d) return '';
    const by: Record<string, number> = {};
    for (const c of d.tool_calls) by[c.tool] = (by[c.tool] ?? 0) + 1;
    const top = Object.entries(by).sort((a, b) => b[1] - a[1]).slice(0, 3).map(([t, n]) => `${t} ${n}x`).join(', ');
    const direct = d.evidence.filter((e) => e.reliability === 'primary').length;
    if (!d.tool_calls.length) return `${roleWord(role)} took no action${d.run.error ? ' before it stopped' : ''}.`;
    return `Most used: ${top}. ${d.evidence.length ? `${direct} of ${plural(d.evidence.length, 'claim')} cite direct data.` : 'No claims recorded.'}`;
  });
  const apiLine = (e: unknown) => `GET /api/runs/${id} returned ${e instanceof ApiError ? e.status : 'an error'}: ${(e as Error)?.message ?? 'no response'}.`;
</script>

<Screen id="run" {title} masthead={false}>
  {#snippet header()}
    {#if d}
      <PageHeader {title} crumbs={crumbsFor('run', title)} meta={desk.current ? meta : [subject, statusWord[d.run.status] ?? d.run.status].filter(Boolean).join(' · ')} actions={desk.current ? actions : actions.slice(0, 1).map((a) => ({ ...a, label: a.label === 'Open the deep dive' ? 'Deep dive' : 'Asset' }))} />
    {:else if q.isError}
      <Banner kind="unavailable" heading="This AI session did not load." text={apiLine(q.error)} action={{ label: 'Retry', onclick: () => q.refetch() }} />
    {:else}
      <Skeleton lines={2} />
    {/if}
  {/snippet}

  {#snippet decision()}
    {#if d && lede}
      <section data-block="lede" aria-label="AI session">
        <Lede kicker={`AI session · ${statusWord[d.run.status] ?? d.run.status}`} head={lede.head} detail={lede.detail} />
        <Counters items={counters} />
      </section>
      {#if d.run.status === 'failed' || d.run.status === 'cancelled'}<RetryStep target="run" id={d.run.id} />{/if}
      <StageFrame screen="run" hint="Pick a step · Up and Down to move · F to focus" {caption} bind:focus panelLabel="Step details">
        {#snippet tabs()}
          {#if tabItems.length > 1}<StageTabs items={tabItems} selected={d.run.id} label="AI sessions of this deep dive" onselect={selectRun} />{/if}
        {/snippet}
        {#snippet stage()}
          <Terminal bind:this={termEl} lines={term} live={running} stream={running ? stream.state : 'live'} lostFor={stream.lostFor} bind:selected {follow}
            arrive={{ key: d.run.id, dir: stageNav.dir }} head={`${roleWord(role).toLowerCase()} · ${d.run.model ?? 'model not known'}`} tail={plural(term.length, 'line')} />
        {/snippet}
        {#snippet rail()}
          <RailButton label="Focus on the transcript" icon={icons.focus} pressed={focus} onclick={() => (focus = !focus)} />
          <RailButton label={theme.resolved === 'night' ? 'Day light' : 'Dusk light'} icon={icons.light} pressed={theme.resolved === 'night'} onclick={() => theme.toggle()} />
          {#if running}<RailButton label="Follow new steps" icon={icons.follow} pressed={follow} onclick={() => (follow = !follow)} />{/if}
          <RailButton label="Close look: the whole input" icon={icons.look} pressed={full} onclick={() => (full = !full)} />
        {/snippet}
        {#snippet pill()}
          <TurnPill label="Steps" back={{ label: 'Previous step', icon: icons.up, onclick: () => { follow = false; termEl?.move(-1); } }}
            middle={{ label: 'Selected step', text: d.tool_calls.length ? `${stepIndex + 1} of ${d.tool_calls.length}` : 'no steps' }}
            forward={{ label: 'Next step', icon: icons.down, onclick: () => termEl?.move(1) }} />
        {/snippet}
        {#snippet panel()}
          <StepPanel key={`${d.run.id}:${selected ?? ''}`} dir={stepDir} index={stepIndex + 1} total={d.tool_calls.length} tool={call?.tool ?? null}
            at={call ? clockS(call.ts) : null} summary={call ? stepSummary(call) : ''} input={call ? JSON.stringify(call.input, null, 2) : ''} {full} {ending} />
        {/snippet}
      </StageFrame>
    {:else if q.isPending}
      <Skeleton lines={10} />
    {/if}
  {/snippet}

  {#snippet list()}
    {#if d}
      <Columns>
        {#snippet main()}
          <section aria-labelledby="cl-h" data-block="claims" {@attach rise(1)}>
            <BlockHead id="cl-h" label="Claims it recorded" meta={d.evidence.length ? 'strongest source first · weight of 100' : ''} />
            {#if claimRows.length}<EvidenceList rows={claimRows} />{:else}<p class="t-secondary muted">{running ? 'No claim recorded yet.' : 'This session recorded no claims.'}</p>{/if}
          </section>
          {#if result}
            <section aria-labelledby="res-h" data-block="result" {@attach rise(2)}>
              <BlockHead id="res-h" label="Result as data" meta="what the AI returned, unedited" />
              <button type="button" class="t-secondary link" aria-expanded={showResult} onclick={() => (showResult = !showResult)}>{showResult ? 'Hide the result' : 'Show the result'}</button>
              {#if showResult}<pre data-raw>{result}</pre>{/if}
            </section>
          {/if}
        {/snippet}
        {#snippet side()}
          <section aria-labelledby="facts-h" {@attach rise(3)}>
            <BlockHead id="facts-h" label="Session" />
            <RowList rows={facts} />
          </section>
        {/snippet}
      </Columns>
    {/if}
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet inspector()}{/snippet}
</Screen>
