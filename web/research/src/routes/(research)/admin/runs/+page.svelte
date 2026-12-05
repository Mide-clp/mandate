<script lang="ts">
  /*
    AI sessions (revamp/research). Masthead and the research strip; the lede (how many used an AI, how many were code
    checks, what they found and cost) beside the breakdown by AI; then every session, AI sessions first and the code
    checks collapsed with the reason their steps and cost are blank said once. A row opens the session.
  */
  import { goto } from '$app/navigation';
  import { Screen, Table, Empty, Inspector, Lede, BlockHead, Columns, Skeleton } from '#lib/components';
  import { runs } from '#lib/table/declarations/runs';
  import { useRuns, useJobs, useCounts, runRows, tallyBy, errorWords } from '#lib/screens/research/query';
  import { runsLede } from '#lib/screens/research/copy';
  import Tally from '#lib/screens/research/Tally.svelte';
  import Stage from '#lib/screens/research/Stage.svelte';
  import Lanes, { type Mark } from '#lib/screens/research/Lanes.svelte';
  import { domainOf, RANGE_NEXT, RANGE_WORD, type Range } from '#lib/screens/research/timeline';
  import { Button } from '#lib/components';
  import { formatUsd } from '#lib/money';

  const q = useRuns();
  const jobs = useJobs();
  const counts = useCounts();
  const rows = $derived(runRows(q.data, jobs.data));
  const lede = $derived(q.data ? runsLede(rows, counts.data) : null);
  let query = $state('');
  const byAi = $derived(tallyBy(rows, (r) => r.who).map((t) => ({ key: t.key, label: t.key, n: t.n, note: rows.find((r) => r.who === t.key)?.kind === 'code' ? 'code, no AI' : undefined })));
  // The stage: one lane per AI (and one for the code checks), each session a mark at its start.
  let tab = $state('all');
  const tabs = $derived([{ key: 'all', label: 'All', n: rows.length }, { key: 'failed', label: 'Failed', n: rows.filter((r) => r.status === 'failed').length }, { key: 'claims', label: 'With claims', n: rows.filter((r) => (r.claims ?? 0) > 0).length }].filter((t) => t.key === 'all' || t.n));
  const inTab = $derived((tab === 'all' ? rows : tab === 'failed' ? rows.filter((r) => r.status === 'failed') : rows.filter((r) => (r.claims ?? 0) > 0)).slice().sort((a, b) => a.started_at.localeCompare(b.started_at)));
  const lanes = $derived(tallyBy(inTab, (r) => r.who).map((t) => ({ key: t.key, label: t.key, n: t.n })));
  let range = $state<Range>('all');
  let picked = $state<string | null>(null);
  let sheet = $state(false);
  $effect(() => { if ((!picked || !inTab.some((r) => r.id === picked)) && inTab.length) picked = inTab[inTab.length - 1].id; });
  const pickedRow = $derived(rows.find((r) => r.id === picked) ?? null);
  const marks = $derived<Mark[]>(inTab.map((r) => {
    const start = Date.parse(r.started_at);
    const secs = r.took ? Number(/^(\d+) s$/.exec(r.took)?.[1] ?? 60) : 1;
    return { id: r.id, lane: r.who, start, end: start + secs * 1000, tone: r.status === 'failed' ? 'failed' : 'done', tip: `${r.who}${r.subject ? ` on ${r.subject}` : ''}: ${r.status}` };
  }));
  const domain = $derived(domainOf(marks, range));
  function stepBy(d: number) { if (!inTab.length) return; const i = inTab.findIndex((r) => r.id === picked); picked = inTab[(i + d + inTab.length) % inTab.length].id; }
  const caption = $derived.by(() => {
    const ai = rows.filter((r) => r.kind === 'ai');
    const aiFailed = ai.filter((r) => r.status === 'failed');
    const cause = aiFailed.length ? tallyBy(aiFailed, (r) => (errorWords(r.error) ?? '').replace(/^.*? is /, '').replace(/^.*? (had|sent|rejected|could not) /, '$1 ').replace(/ \(error \d+\)\.$/, ''))[0] : null;
    if (ai.length && aiFailed.length === ai.length) return `Every AI session failed${cause && cause.key ? `; the most common cause: ${cause.key}` : ''}. The code checks kept running. Showing ${RANGE_WORD[range]}.`;
    return `${aiFailed.length} of ${ai.length} AI sessions failed. Showing ${RANGE_WORD[range]}.`;
  });
  const pad = (n: number) => String(n).padStart(2, '0');
  const when = (iso: string) => { const d = new Date(iso); return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`; };
</script>

<Screen id="runs" title="AI sessions" mastMeta={q.data ? `${rows.length} sessions` : undefined}>
  {#snippet decision()}
    <div class="top">
      <Columns>
        {#snippet main()}
          {#if lede}<Lede kicker={lede.kicker} figure={lede.figure} head={lede.head} detail={lede.detail} />{:else}<Skeleton lines={2} />{/if}
        {/snippet}
        {#snippet side()}
          <section aria-labelledby="ai-h">
            <BlockHead id="ai-h" label="Who did the work" meta="tap to find them" />
            {#if q.data}<Tally items={byAi} picked={query || null} onpick={(k) => (query = query === k ? '' : k)} />{:else}<Skeleton lines={3} />{/if}
          </section>
        {/snippet}
      </Columns>
      <section aria-labelledby="ln-h">
        <BlockHead id="ln-h" label="Who worked when" meta="one row per AI; marks at the start time, UTC" />
        <div class="stage">
          <Stage id="runs" label="Who worked when" {tabs} bind:tab bind:sheet panelKey={picked} {caption} hint="Hover a mark. [ and ] step in time, F expands."
            step={{ label: pickedRow ? `${pickedRow.who}, ${when(pickedRow.started_at)}` : 'Nothing picked', prev: () => stepBy(-1), next: () => stepBy(1) }}
            tools={[{ key: 'range', label: `Showing ${RANGE_WORD[range]}; switch to ${RANGE_WORD[RANGE_NEXT[range]]}`, glyph: 'clock', pressed: range !== 'all', onclick: () => (range = RANGE_NEXT[range]) }]}>
            {#snippet stage({ dir })}
              <Lanes {lanes} {marks} {domain} {picked} {dir} setKey={tab} label={`${marks.length} sessions on a time axis`} onpick={(id) => (picked = id)} onopen={(id) => goto(`/research/admin/runs/${id}`)} />
            {/snippet}
            {#snippet panel()}
              {#if pickedRow}
                <p class="t-label pk-kick">{pickedRow.status === 'failed' ? 'Failed' : 'Finished'} · {when(pickedRow.started_at)} UTC</p>
                <h3 class="pk-name">{pickedRow.who}</h3>
                <p class="pk-sum">{errorWords(pickedRow.error) ?? (pickedRow.subject ? `Worked on ${pickedRow.subject}.` : 'Finished without an error.')}</p>
                <dl class="pk-facts">
                  <div><dt class="t-caption">Claims added</dt><dd class="t-data">{pickedRow.claims ?? 0}</dd></div>
                  <div><dt class="t-caption">Steps</dt><dd class="t-data">{pickedRow.steps ?? 'n/a'}</dd></div>
                  <div><dt class="t-caption">Actions</dt><dd class="t-data">{pickedRow.actions ?? 'n/a'}</dd></div>
                  <div><dt class="t-caption">Cost</dt><dd class="t-data">{pickedRow.cost === null ? 'not recorded' : formatUsd(pickedRow.cost)}</dd></div>
                </dl>
                <div class="pk-verbs"><Button size="sm" variant="primary" onclick={() => goto(`/research/admin/runs/${pickedRow.id}`)}>Open session</Button></div>
              {/if}
            {/snippet}
          </Stage>
        </div>
      </section>
    </div>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    <section aria-labelledby="sess-h">
      <BlockHead id="sess-h" label="Sessions" meta="Newest first" />
      <div class="tbl">
        <Table decl={runs} {rows} bind:query label="AI sessions"
          state={{ loading: q.isPending, error: q.isError ? (q.error as Error).message : null }}
          onopen={(r) => goto(`/research/admin/runs/${r.id}`)} onaction={(_a, rs) => goto(`/research/admin/runs/${rs[0].id}`)}>
          {#snippet empty()}<Empty status={q.status} count={rows.length} type="first-use" screen="research.runs" heading="No AI sessions yet." line="Sessions appear when a safety check or a deep dive runs." replacesHeading />{/snippet}
        </Table>
      </div>
    </section>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="AI session" />{/snippet}
</Screen>

<style>
  .top { display: grid; gap: var(--size-6); }
  .tbl { margin-top: var(--size-3); }
  .stage { margin-top: var(--size-4); }
  .pk-kick { margin: 0; color: var(--fg-muted); }
  .pk-name { margin: var(--size-1) 0 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; letter-spacing: var(--tracking-h2); }
  .pk-sum { margin: var(--size-3) 0 0; text-wrap: pretty; }
  .pk-facts { display: grid; grid-template-columns: 1fr 1fr; gap: var(--size-3) var(--size-4); margin: var(--size-4) 0 0; }
  .pk-facts div { display: grid; gap: 2px; }
  .pk-facts dt { color: var(--fg-muted); }
  .pk-facts dd { margin: 0; }
  .pk-verbs { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); margin-top: var(--size-4); }
</style>
