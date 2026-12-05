<script lang="ts">
  /*
    Deep dives (revamp/research). Masthead and the research strip; the lede (how many, how they ended, what they
    cost) beside the reasons they failed; then every deep dive grouped in progress, finished, failed. A row opens
    the deep dive.
  */
  import { goto } from '$app/navigation';
  import { Screen, Table, Empty, Inspector, Lede, BlockHead, Columns, Skeleton } from '#lib/components';
  import { bundles } from '#lib/table/declarations/bundles';
  import { useBundles, bundleRows, bundleWhy, tallyBy } from '#lib/screens/research/query';
  import { bundlesLede } from '#lib/screens/research/copy';
  import Tally from '#lib/screens/research/Tally.svelte';
  import Stage from '#lib/screens/research/Stage.svelte';
  import Lanes, { type Mark } from '#lib/screens/research/Lanes.svelte';
  import { domainOf, RANGE_NEXT, RANGE_WORD, type Range } from '#lib/screens/research/timeline';
  import { Button } from '#lib/components';
  import { formatUsd } from '#lib/money';

  const q = useBundles();
  const rows = $derived(bundleRows(q.data));
  const lede = $derived(q.data ? bundlesLede(rows) : null);
  let query = $state('');
  const reasons = $derived(tallyBy(rows, (r) => (r.status === 'failed' ? (bundleWhy(r.error) ?? 'No reason recorded.') : null)).slice(0, 5).map((t) => ({ key: t.key, label: t.key.replace(/\.$/, ''), n: t.n })));
  // The stage: every deep dive as a mark on time, one lane per outcome.
  const laneOf = (st: string) => (['running', 'waiting', 'queued'].includes(st) ? 'active' : st === 'done' ? 'done' : 'failed');
  const LANES = [{ key: 'active', label: 'In progress' }, { key: 'done', label: 'Finished' }, { key: 'failed', label: 'Failed' }];
  let tab = $state('all');
  const tabs = $derived([{ key: 'all', label: 'All', n: rows.length }, ...LANES.map((l) => ({ key: l.key, label: l.label, n: rows.filter((r) => laneOf(r.status) === l.key).length })).filter((t) => t.n)]);
  const inTab = $derived((tab === 'all' ? rows : rows.filter((r) => laneOf(r.status) === tab)).slice().sort((a, b) => a.started_at.localeCompare(b.started_at)));
  const lanes = $derived(LANES.map((l) => ({ ...l, n: inTab.filter((r) => laneOf(r.status) === l.key).length })).filter((l) => l.n));
  let range = $state<Range>('all');
  let picked = $state<string | null>(null);
  let sheet = $state(false);
  $effect(() => { if ((!picked || !inTab.some((r) => r.id === picked)) && inTab.length) picked = inTab[inTab.length - 1].id; });
  const pickedRow = $derived(rows.find((r) => r.id === picked) ?? null);
  const TONE: Record<string, Mark['tone']> = { done: 'done', failed: 'failed', waiting: 'waiting' };
  const marks = $derived<Mark[]>(inTab.map((r) => {
    const start = Date.parse(r.started_at);
    const end = r.finished_at ? Date.parse(r.finished_at) : Date.now();
    return { id: r.id, lane: laneOf(r.status), start, end, tone: TONE[r.status] ?? 'other', tip: `${r.subject}: ${r.status}${r.took ? `, took ${r.took}` : ''}` };
  }));
  const domain = $derived(domainOf(marks, range));
  function stepBy(d: number) { if (!inTab.length) return; const i = inTab.findIndex((r) => r.id === picked); picked = inTab[(i + d + inTab.length) % inTab.length].id; }
  const caption = $derived.by(() => {
    const failed = rows.filter((r) => r.status === 'failed');
    const fast = failed.filter((r) => r.finished_at && Date.parse(r.finished_at) - Date.parse(r.started_at) <= 10_000).length;
    return failed.length ? `${failed.length} of ${rows.length} failed; ${fast} of those stopped within 10 s. Showing ${RANGE_WORD[range]}.` : `None failed. Showing ${RANGE_WORD[range]}.`;
  });
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  const when = (iso: string) => { const d = new Date(iso); return `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')}`; };
</script>

<Screen id="bundles" title="Deep dives" mastMeta={q.data ? `${rows.length} deep dives` : undefined}>
  {#snippet decision()}
    <div class="top">
      <Columns>
        {#snippet main()}
          {#if lede}<Lede kicker={lede.kicker} figure={lede.figure} head={lede.head} detail={lede.detail} />{:else}<Skeleton lines={2} />{/if}
        {/snippet}
        {#snippet side()}
          <section aria-labelledby="why-h">
            <BlockHead id="why-h" label="Why they failed" meta="tap to find them" />
            {#if q.data && reasons.length}<Tally items={reasons} onpick={(k) => (query = k.split(';')[0].replace(/\.$/, ''))} />
            {:else if q.data}<p class="t-secondary muted">No deep dive has failed.</p>
            {:else}<Skeleton lines={3} />{/if}
          </section>
        {/snippet}
      </Columns>
      <section aria-labelledby="tl-h">
        <BlockHead id="tl-h" label="When they ran" meta="each mark one deep dive, start to finish, UTC" />
        <div class="stage">
          <Stage id="bundles" label="When they ran" {tabs} bind:tab bind:sheet panelKey={picked} {caption} hint="Hover a mark. [ and ] step in time, F expands."
            step={{ label: pickedRow ? `${pickedRow.subject}, ${when(pickedRow.started_at)}` : 'Nothing picked', prev: () => stepBy(-1), next: () => stepBy(1) }}
            tools={[{ key: 'range', label: `Showing ${RANGE_WORD[range]}; switch to ${RANGE_WORD[RANGE_NEXT[range]]}`, glyph: 'clock', pressed: range !== 'all', onclick: () => (range = RANGE_NEXT[range]) }]}>
            {#snippet stage({ dir })}
              <Lanes {lanes} {marks} {domain} {picked} {dir} setKey={tab} label={`${marks.length} deep dives on a time axis`} onpick={(id) => (picked = id)} onopen={(id) => goto(`/research/deep-dives/${id}`)} />
            {/snippet}
            {#snippet panel()}
              {#if pickedRow}
                <p class="t-label pk-kick">{pickedRow.status === 'failed' ? 'Failed' : pickedRow.status === 'done' ? 'Finished' : 'In progress'} · {when(pickedRow.started_at)}</p>
                <h3 class="pk-name">{pickedRow.subject}</h3>
                <p class="pk-sum">{bundleWhy(pickedRow.error) ?? (pickedRow.report_id ? 'A report was written.' : 'No report yet.')}</p>
                <dl class="pk-facts">
                  <div><dt class="t-caption">AI sessions</dt><dd class="t-data">{pickedRow.runs}</dd></div>
                  <div><dt class="t-caption">Cost</dt><dd class="t-data">{pickedRow.cost === null ? 'not recorded' : formatUsd(pickedRow.cost)}</dd></div>
                  <div><dt class="t-caption">Budget</dt><dd class="t-data">{pickedRow.budget === null ? 'n/a' : formatUsd(pickedRow.budget)}</dd></div>
                  <div><dt class="t-caption">Took</dt><dd class="t-data">{pickedRow.took ?? 'still running'}</dd></div>
                </dl>
                <div class="pk-verbs"><Button size="sm" variant="primary" onclick={() => goto(`/research/deep-dives/${pickedRow.id}`)}>Open deep dive</Button>{#if pickedRow.subject_id}<Button size="sm" variant="link" href={`/research/assets/${pickedRow.subject_id}`}>Open asset</Button>{/if}</div>
              {/if}
            {/snippet}
          </Stage>
        </div>
      </section>
    </div>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    <section aria-labelledby="dives-h">
      <BlockHead id="dives-h" label="Deep dives" meta="Newest first" />
      <div class="tbl">
        <Table decl={bundles} {rows} bind:query label="Deep dives"
          state={{ loading: q.isPending, error: q.isError ? (q.error as Error).message : null }}
          onopen={(r) => goto(`/research/deep-dives/${r.id}`)} onaction={(a, rs) => { const r = rs[0]; if (a === 'open') goto(`/research/deep-dives/${r.id}`); else if (a === 'subject' && r.subject_id) goto(`/research/assets/${r.subject_id}`); }}>
          {#snippet empty()}<Empty status={q.status} count={rows.length} type="first-use" screen="research.bundles" heading="No deep dives yet." line="A deep dive starts when a screened idea is picked, or when you start one from Ideas." replacesHeading />{/snippet}
        </Table>
      </div>
    </section>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Deep dive" />{/snippet}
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
  .muted { margin: var(--size-2) 0 0; color: var(--fg-muted); }
</style>
