<script lang="ts">
  /*
    Claims (revamp/research). Masthead and the research strip; the lede (how many claims, for and against, how many
    from direct data, which asset has most) beside how far the sources can be trusted; then every claim grouped by
    asset, the newest four open. A click shows the excerpt in place; Source opens it.
  */
  import { goto } from '$app/navigation';
  import { Screen, Table, Empty, Inspector, Lede, BlockHead, Columns, Skeleton, Button, RelativeTime } from '#lib/components';
  import { evidence } from '#lib/table/declarations/evidence';
  import { useEvidence, useCounts, claimRows, tallyBy, TRUST, type ClaimRow } from '#lib/screens/research/query';
  import { evidenceLede } from '#lib/screens/research/copy';
  import Tally from '#lib/screens/research/Tally.svelte';
  import Stage from '#lib/screens/research/Stage.svelte';
  import Balance, { type BalanceItem } from '#lib/screens/research/Balance.svelte';

  const q = useEvidence();
  const counts = useCounts();
  const rows = $derived(claimRows(q.data));
  const lede = $derived(q.data ? evidenceLede(rows, counts.data) : null);
  let preset = $state(0);
  let query = $state('');
  const trust = $derived(['primary', 'official', 'secondary', 'social', 'unknown'].map((k) => ({ key: k, label: TRUST[k], n: rows.filter((r) => r.reliability === k).length, pro: rows.filter((r) => r.reliability === k && r.stance === 'for').length })).filter((t) => t.n).map((t) => ({ key: t.key, label: t.label, n: t.n, note: `${t.pro} for` })));
  const pretty = (s: string | null) => { if (!s) return null; try { return JSON.stringify(JSON.parse(s), null, 1).replace(/[{}"]/g, '').trim(); } catch { return s; } };
  function onaction(a: string, rs: ClaimRow[]) {
    const r = rs[0];
    if (a === 'source' && r.source_url) window.open(r.source_url, '_blank', 'noopener');
    else if (a === 'run') goto(`/research/admin/runs/${r.run_id}`);
  }
  // The stage: for and against per asset, the twelve assets with the most claims.
  let tab = $state('all');
  let directOnly = $state(false);
  let sheet = $state(false);
  const tabs = $derived([{ key: 'all', label: 'All', n: rows.length }, { key: 'for', label: 'For', n: rows.filter((r) => r.stance === 'for').length }, { key: 'against', label: 'Against', n: rows.filter((r) => r.stance === 'against').length }]);
  const pool = $derived(rows.filter((r) => (tab === 'all' || r.stance === tab) && (!directOnly || r.reliability === 'primary')));
  const items = $derived.by<BalanceItem[]>(() => {
    const by: Record<string, BalanceItem> = {};
    const order: string[] = [];
    for (const r of pool) {
      if (!by[r.asset]) { by[r.asset] = { key: r.asset, label: r.asset, pro: 0, con: 0, proDirect: 0, conDirect: 0 }; order.push(r.asset); }
      const it = by[r.asset];
      if (r.stance === 'for') { it.pro++; if (r.reliability === 'primary') it.proDirect++; } else { it.con++; if (r.reliability === 'primary') it.conDirect++; }
    }
    return order.map((k) => by[k]).sort((a, b) => b.pro + b.con - (a.pro + a.con)).slice(0, 12);
  });
  let picked = $state<string | null>(null);
  $effect(() => { if ((!picked || !items.some((i) => i.key === picked)) && items[0]) picked = items[0].key; });
  const pickedClaims = $derived(pool.filter((r) => r.asset === picked));
  function stepBy(d: number) { if (!items.length) return; const i = items.findIndex((x) => x.key === picked); picked = items[(i + d + items.length) % items.length].key; }
  const caption = $derived.by(() => {
    const doms = tallyBy(rows, (r) => r.domain)[0];
    const direct = rows.filter((r) => r.reliability === 'primary').length;
    return `${doms ? `Most claims come from ${doms.key} (${doms.n}). ` : ''}${direct} of ${rows.length} are direct data; solid bars are direct data, light bars are other sources.`;
  });
</script>

<Screen id="evidence" title="Evidence" mastMeta={q.data ? `${rows.length} shown` : undefined}>
  {#snippet decision()}
    <div class="top">
      <Columns>
        {#snippet main()}
          {#if lede}<Lede kicker={lede.kicker} figure={lede.figure} head={lede.head} detail={lede.detail} />{:else}<Skeleton lines={2} />{/if}
        {/snippet}
        {#snippet side()}
          <section aria-labelledby="trust-h">
            <BlockHead id="trust-h" label="Where claims come from" meta="direct data counts most" />
            {#if q.data}<Tally items={trust} />{:else}<Skeleton lines={3} />{/if}
          </section>
        {/snippet}
      </Columns>
      <section aria-labelledby="bal-h">
        <BlockHead id="bal-h" label="Supporting and contradicting" meta="the twelve assets with the most claims" />
        <div class="stage">
          <Stage id="evidence" label="For and against" {tabs} bind:tab bind:sheet panelKey={`${picked}:${tab}:${directOnly}`} {caption} hint="Pick an asset. Up and Down move, [ and ] step, F expands."
            step={{ label: picked ?? 'Nothing picked', prev: () => stepBy(-1), next: () => stepBy(1) }}
            tools={[{ key: 'direct', label: directOnly ? 'Show every source' : 'Direct data only', glyph: 'shield-check', pressed: directOnly, onclick: () => (directOnly = !directOnly) }]}>
            {#snippet stage({ dir })}
              <Balance {items} {picked} {dir} setKey={`${tab}:${directOnly}`} label="Supporting and contradicting claims per asset" onpick={(k) => (picked = k)} />
            {/snippet}
            {#snippet panel()}
              {#if picked}
                <p class="t-label pk-kick">{pickedClaims.filter((c) => c.stance === 'for').length} supporting · {pickedClaims.filter((c) => c.stance === 'against').length} contradicting</p>
                <h3 class="pk-name">{picked}</h3>
                <ul class="pk-list">
                  {#each pickedClaims.slice(0, 5) as c (c.id)}<li><span class="st" class:con={c.stance === 'against'}>{c.stance === 'for' ? 'Supporting' : 'Contradicting'}</span> {c.claim}</li>{/each}
                </ul>
                {#if pickedClaims.length > 5}<p class="t-secondary pk-meta">{pickedClaims.length - 5} more in the table below.</p>{/if}
                <div class="pk-verbs"><Button size="sm" variant="primary" onclick={() => { query = picked ?? ''; document.querySelector('[data-table-wrap="evidence"]')?.scrollIntoView({ behavior: 'smooth' }); }}>Show its claims</Button></div>
              {/if}
            {/snippet}
          </Stage>
        </div>
      </section>
    </div>
  {/snippet}
  {#snippet note()}{/snippet}
  {#snippet list()}
    <section aria-labelledby="claims-h">
      <BlockHead id="claims-h" label="Claims" meta="By asset, newest first" />
      <div class="tbl">
        <Table decl={evidence} {rows} bind:preset bind:query label="Claims"
          state={{ loading: q.isPending, error: q.isError ? (q.error as Error).message : null }}
          onopen={(r) => goto(`/research/admin/runs/${r.run_id}`)} {onaction}>
          {#snippet expanded(r: ClaimRow)}
            <div class="peek">
              {#if pretty(r.excerpt)}<pre class="ex">{pretty(r.excerpt)}</pre>{:else}<p class="t-secondary muted">No excerpt was kept for this claim.</p>{/if}
              <div class="meta t-secondary">
                <span>Found <RelativeTime at={r.created_at} /></span>
                {#if r.source_url}<Button size="sm" variant="link" href={r.source_url}>{r.domain ?? 'Source'}</Button>{/if}
                <Button size="sm" variant="link" href={`/research/admin/runs/${r.run_id}`}>AI session</Button>
              </div>
            </div>
          {/snippet}
          {#snippet empty()}<Empty status={q.status} count={rows.length} type="first-use" screen="research.evidence" heading="No claims yet." line="Claims appear when a safety check or an analyst records what it found and where." replacesHeading />{/snippet}
        </Table>
      </div>
    </section>
  {/snippet}
  {#snippet inspector()}<Inspector open={false} kind="Claim" />{/snippet}
</Screen>

<style>
  .top { display: grid; gap: var(--size-6); }
  .tbl { margin-top: var(--size-3); }
  .stage { margin-top: var(--size-4); }
  .pk-kick { margin: 0; color: var(--fg-muted); }
  .pk-name { margin: var(--size-1) 0 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); font-weight: 500; letter-spacing: var(--tracking-h2); overflow-wrap: anywhere; }
  .pk-list { display: grid; gap: var(--size-2); margin: var(--size-3) 0 0; padding: 0; list-style: none; }
  .pk-list li { font-size: var(--text-secondary); line-height: var(--text-secondary-lh); }
  .st { font-weight: 500; }
  .st.con { color: var(--fg-danger); }
  .pk-meta { margin: var(--size-2) 0 0; color: var(--fg-muted); }
  .pk-verbs { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); margin-top: var(--size-4); }
  .peek { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--size-6); align-items: start; padding: var(--size-2) 0 var(--size-1) var(--size-3); }
  .ex { margin: 0; max-height: 160px; overflow: auto; color: var(--fg); white-space: pre-wrap; word-break: break-all; }
  .meta { display: flex; align-items: center; gap: var(--size-3); color: var(--fg-muted); white-space: nowrap; }
  .muted { margin: 0; color: var(--fg-muted); }
</style>
