<script lang="ts">
  /*
    All assets (revamp/research). Masthead and the research strip; the lede (how many, of what kind, how many have
    been researched) beside the stage filter; then the index, grouped by kind and filtered by stage, searchable.
    Click or Enter opens the asset.
  */
  import { goto } from '$app/navigation';
  import { Screen, Table, Empty, Inspector, Lede, BlockHead, Columns, Skeleton } from '#lib/components';
  import { assets } from '#lib/table/declarations/assets';
  import { useSubjectPages, SUBJECT_PAGE, useReports, useCounts, subjectRows, tallyBy, type SubjectRow } from '#lib/screens/research/query';
  import { assetsLede } from '#lib/screens/research/copy';
  import { assetVerbs } from '#lib/screens/research/verbs.svelte';
  import Tally from '#lib/screens/research/Tally.svelte';
  import Stage from '#lib/screens/research/Stage.svelte';
  import Coverage from '#lib/screens/research/Coverage.svelte';
  import { stageWord } from '#lib/components/StatusLozenge.svelte';
  import { Button } from '#lib/components';

  const subjects = useSubjectPages();
  const reports = useReports();
  const counts = useCounts();
  const verbs = assetVerbs();
  const rows = $derived(subjectRows(subjects.data, reports.data));
  const lede = $derived(subjects.data ? assetsLede(rows, counts.data) : null);
  let preset = $state(0);
  let selected = $state<string[]>([]);
  // The side column: what kinds of asset the index holds; a line opens and scrolls to that group.
  const MAIN = ['coin', 'token', 'protocol', 'stock'];
  const NAMES: Record<string, string> = { coin: 'Coins', token: 'Tokens', protocol: 'Protocols', stock: 'Stocks', other: 'Currencies, cash and tests' };
  const kinds = $derived([...MAIN, 'other'].map((k) => {
    const members = rows.filter((r) => (k === 'other' ? !MAIN.includes(r.kind) : r.kind === k));
    return { key: k, label: NAMES[k], n: members.length, note: members.some((r) => r.score !== null) ? `${members.filter((r) => r.score !== null).length} researched` : undefined };
  }).filter((k) => k.n));
  function jump(k: string) {
    preset = 0;
    const el = document.querySelector<HTMLElement>(`[data-table="assets"] tr[data-group="${k}"]`);
    el?.querySelector<HTMLButtonElement>('button[aria-expanded="false"]')?.click();
    queueMicrotask(() => el?.scrollIntoView({ block: 'start', behavior: 'smooth' }));
  }
  // The stage: kind against stage; a picked cell filters the index below.
  const STAGES = ['candidate', 'scouted', 'researched', 'watchlist', 'position', 'exited'];
  const kindOf = (r: SubjectRow) => (MAIN.includes(r.kind) ? r.kind : 'other');
  let tab = $state('all');
  const base = $derived(tab === 'all' ? rows : rows.filter((r) => r.score !== null));
  const tabs = $derived([{ key: 'all', label: 'All', n: rows.length }, { key: 'scored', label: 'Researched', n: rows.filter((r) => r.score !== null).length }]);
  const gridRows = $derived([...MAIN, 'other'].filter((k) => rows.some((r) => kindOf(r) === k)).map((k) => ({ key: k, label: NAMES[k] })));
  const gridCols = $derived(STAGES.filter((st) => rows.some((r) => r.stage === st)).map((k) => ({ key: k, label: stageWord[k] })));
  const count = (k: string, st: string) => base.filter((r) => kindOf(r) === k && r.stage === st).length;
  let cell = $state<{ row: string; col: string } | null>(null);
  let filter = $state<{ row: string; col: string } | null>(null);
  let sheet = $state(false);
  $effect(() => { if (!cell && gridRows.length && gridCols.length) { let best = { row: gridRows[0].key, col: gridCols[0].key, n: -1 }; for (const r of gridRows) for (const c of gridCols) { const n = count(r.key, c.key); if (n > best.n) best = { row: r.key, col: c.key, n }; } cell = { row: best.row, col: best.col }; } });
  const inCell = $derived(cell ? base.filter((r) => kindOf(r) === cell!.row && r.stage === cell!.col) : []);
  const tableRows = $derived(filter ? rows.filter((r) => kindOf(r) === filter!.row && r.stage === filter!.col) : rows);
  const cellOrder = $derived(gridRows.flatMap((r) => gridCols.map((c) => ({ row: r.key, col: c.key }))).filter((x) => count(x.row, x.col) > 0));
  function stepBy(d: number) { if (!cellOrder.length) return; const i = cellOrder.findIndex((x) => x.row === cell?.row && x.col === cell?.col); cell = cellOrder[(i + d + cellOrder.length) % cellOrder.length]; }
  const caption = $derived.by(() => {
    const scored = rows.filter((r) => r.score !== null);
    const byKind = tallyBy(scored, (r) => NAMES[kindOf(r)])[0];
    const stuck = rows.filter((r) => r.stage === 'candidate').length;
    return `${byKind ? `${byKind.key} carry the research: ${byKind.n} of ${scored.length} scored assets.` : 'Nothing is scored yet.'} ${stuck} assets are still ideas waiting for an initial screen.`;
  });
</script>

<Screen id="subjects" title="All assets" mastMeta={subjects.data ? `${rows.length} assets` : undefined}>
  {#snippet decision()}
    <div class="top">
      <Columns>
        {#snippet main()}
          {#if lede}<Lede kicker={lede.kicker} figure={lede.figure} head={lede.head} detail={lede.detail} />{:else}<Skeleton lines={2} />{/if}
        {/snippet}
        {#snippet side()}
          <section aria-labelledby="show-h">
            <BlockHead id="show-h" label="By kind" meta="tap to open the group" />
            {#if subjects.data}<Tally items={kinds} onpick={jump} />{:else}<Skeleton lines={4} />{/if}
          </section>
        {/snippet}
      </Columns>
      <section aria-labelledby="cov-h">
        <BlockHead id="cov-h" label="Coverage" meta="kind against stage; square area is the count" />
        <div class="stage">
          <Stage id="subjects" label="Coverage" {tabs} bind:tab bind:sheet panelKey={cell ? `${cell.row}:${cell.col}:${tab}` : null} {caption}
            hint="Pick a cell. Arrows move, Enter filters the index, F expands."
            step={{ label: cell ? `${NAMES[cell.row]}, ${stageWord[cell.col]}` : 'Nothing picked', prev: () => stepBy(-1), next: () => stepBy(1) }}>
            {#snippet stage()}
              <Coverage rows={gridRows} cols={gridCols} {count} picked={cell} label="Assets by kind and stage" onpick={(r, c) => (cell = { row: r, col: c })} onopen={(r, c) => (filter = { row: r, col: c })} />
            {/snippet}
            {#snippet panel()}
              {#if cell}
                <p class="t-label pk-kick">{stageWord[cell.col]}</p>
                <h3 class="pk-name">{NAMES[cell.row]}</h3>
                <p class="t-data pk-fig">{inCell.length}<small> {inCell.length === 1 ? 'asset' : 'assets'}</small></p>
                <p class="t-secondary pk-meta">{inCell.filter((r) => r.score !== null).length} with an evidence strength{inCell.length ? `: ${inCell.slice().sort((a, b) => (b.score ?? -1) - (a.score ?? -1)).slice(0, 4).map((r) => r.name).join(', ')}${inCell.length > 4 ? ' and more' : ''}.` : '.'}</p>
                <div class="pk-verbs">
                  {#if filter?.row === cell.row && filter?.col === cell.col}<Button size="sm" onclick={() => (filter = null)}>Show the whole index</Button>
                  {:else}<Button size="sm" variant="primary" onclick={() => (filter = cell)}>Filter the index</Button>{/if}
                </div>
              {/if}
            {/snippet}
          </Stage>
        </div>
      </section>
    </div>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    <section aria-labelledby="idx-h">
      <BlockHead id="idx-h" label="Index" meta={filter ? `${NAMES[filter.row]}, ${stageWord[filter.col]} only` : 'By kind, last change first'} />
      {#if filter}<p class="chip t-secondary">Showing {NAMES[filter.row]} at {stageWord[filter.col]}. <Button size="sm" variant="link" onclick={() => (filter = null)}>Clear</Button></p>{/if}
      <div class="tbl">
        <Table decl={assets} rows={tableRows} bind:preset bind:selected label="All assets" pending={verbs.pending} moving={verbs.moving}
          state={{ loading: subjects.isPending, error: subjects.isError ? (subjects.error as Error).message : null }}
          onopen={(r) => goto(`/research/assets/${r.id}`)} onaction={(a, rs) => verbs.run(a, rs)}>
          {#snippet empty()}<Empty status={subjects.status} count={rows.length} type="first-use" screen="research.assets" heading="No assets yet." line="Assets appear once an idea passes the safety checks." replacesHeading />{/snippet}
        </Table>
        {#if subjects.hasMore}<p class="t-secondary loadmore" data-load-more>Showing {subjects.data?.length ?? 0} of {counts.data?.subjects ?? 'more'} assets. <button type="button" class="link" disabled={subjects.loadingMore} onclick={() => subjects.more()}>{subjects.loadingMore ? 'Loading...' : `Load ${SUBJECT_PAGE} more`}</button></p>{/if}
      </div>
    </section>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Asset" />{/snippet}
</Screen>

<style>
  .loadmore { margin: var(--size-3) 0 0; color: var(--fg-muted); }
  .top { display: grid; gap: var(--size-6); }
  .tbl { margin-top: var(--size-3); }
  .chip { display: flex; align-items: center; gap: var(--size-2); margin: var(--size-2) 0 0; color: var(--fg-muted); }
  .stage { margin-top: var(--size-4); }
  .pk-kick { margin: 0; color: var(--fg-muted); }
  .pk-name { margin: var(--size-1) 0 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; letter-spacing: var(--tracking-h2); }
  .pk-fig { margin: var(--size-3) 0 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; }
  .pk-fig small { font-family: var(--font-sans); font-size: var(--text-label); color: var(--fg-muted); font-weight: 400; }
  .pk-meta { margin: var(--size-2) 0 0; color: var(--fg-muted); text-wrap: pretty; }
  .pk-verbs { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); margin-top: var(--size-4); }
</style>
