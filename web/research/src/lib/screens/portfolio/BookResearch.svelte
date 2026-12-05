<!--
  BookResearch: the confirms behind the book's research actions (operator, 14 Oct 2026). One component owns the four
  designed confirms, the same anatomy as the Watchlists' Research this (ConfirmDialog, rung 2: it spends money):
    Research this: the core's preview read fresh (never a stale cost), then the cost with the model, the per deep dive
    cap and where the Deep research budget stands (watchlist researchCopy); one already on its way, or a block, answers
    in a toast instead of a dialog with nothing to confirm.
    Build thesis / Rebuild thesis: what the build does, its usual cost and the Portfolio jobs budget's sentence.
    Research all positions and Refresh all theses: the total, the budget's room and one row per position with its cost
    or the plain reason it is left out.
  The page calls the exported askResearch(row), askThesis(row), askBatch('research' | 'theses'); every confirm posts to
  the core in the operator's lane and the toast says where the work went. Nothing is sent before a confirm.
  Props: pid (the book), view (PositionsView; the batches read it), onasking(subject, what) so the row's button can
  show it is checking.
  Hooks: [data-dialog="position-research" | "position-thesis" | "book-research-all" | "book-theses-all"].
-->
<script lang="ts">
  import { toast } from 'svelte-sonner';
  import { useQueryClient } from '@tanstack/svelte-query';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import { researchCopy, apiWords } from '#lib/screens/watchlist/words';
  import type { PositionRow, PositionsView } from './review-api';
  import { fetchPositionPreview, useResearchPosition, usePositionThesis, useResearchAll, useThesesAll } from './query';
  import { thesisCopy, batchResearchCopy, batchThesesCopy } from './research';

  let { pid, view, onasking }: { pid: string; view: PositionsView | null | undefined; onasking?: (subject: string | null, what: 'research' | 'thesis' | null) => void } = $props();

  const qc = useQueryClient();
  const research = useResearchPosition();
  const thesis = usePositionThesis();
  const all = useResearchAll();
  const theses = useThesesAll();

  type Ask = { key: string; kind: string; title: string; body: string; rows?: { label: string; value: string }[]; confirm: string; run: () => Promise<unknown> };
  let ask = $state<Ask | null>(null);
  let open = $state(false);
  let busy = false;

  export async function askResearch(r: PositionRow) {
    if (busy) return;
    if (r.why && !r.open) { toast(r.why); return; }
    busy = true; onasking?.(r.subject_id, 'research');
    try {
      const p = await fetchPositionPreview(qc, pid, r.subject_id);
      const c = researchCopy({ ...p, name: p.name || r.ticker });
      if (c.blocked) { toast(`${c.title}. ${c.body}`.replace(/\.\. /, '. ')); return; }
      ask = { key: 'position-research', kind: 'DEEP DIVE', title: c.title, body: c.body, confirm: c.confirm, run: async () => {
        await research.mutateAsync({ pid, subject: r.subject_id });
        toast('waits' in c && c.waits ? `Queued a deep dive for ${r.ticker}. It waits for the budget, as the confirm said.` : `Queued a deep dive for ${r.ticker}. Its thesis is rebuilt from the report when it lands.`);
      } };
      open = true;
    } catch (e) { toast(`Could not check ${r.ticker} for research: ${apiWords((e as Error).message)}.`); }
    finally { busy = false; onasking?.(null, null); }
  }

  export function askThesis(r: PositionRow) {
    if (!view) return;
    if (!r.thesis.action) { toast(r.thesis.why || `Nothing to build for ${r.ticker} now.`); return; }
    const c = thesisCopy(r, view);
    ask = { key: 'position-thesis', kind: 'THESIS', title: c.title, body: c.body, confirm: c.confirm, run: async () => {
      const out = await thesis.mutateAsync({ pid, subject: r.subject_id });
      toast(out.action === 'rebuild' ? `Rebuild queued for ${r.ticker}; the new version waits on the asset page for you to accept it.` : `Thesis build queued for ${r.ticker}; its chip says when it stands.`);
    } };
    open = true;
  }

  export function askBatch(what: 'research' | 'theses') {
    if (!view) return;
    const c = what === 'research' ? batchResearchCopy(view) : batchThesesCopy(view);
    if (c.blocked) { toast(`${c.title}. ${c.body}`); return; }
    ask = { key: what === 'research' ? 'book-research-all' : 'book-theses-all', kind: what === 'research' ? 'DEEP DIVES' : 'THESES', title: c.title, body: c.body, rows: c.rows, confirm: c.confirm,
      run: async () => {
        const out = what === 'research' ? await all.mutateAsync(pid) : await theses.mutateAsync(pid);
        const left = out.results.filter((x) => x.status !== 'queued');
        const noun = what === 'research' ? 'deep dive' : 'thesis build';
        toast(`Queued ${out.queued} ${noun}${out.queued === 1 ? '' : 's'}${left.length ? `; ${left.length} not queued (${left.map((x) => x.name).join(', ')})` : ''}.`);
      } };
    open = true;
  }
</script>

{#if ask && open}
  <ConfirmDialog bind:open key={ask.key} kind={ask.kind} title={ask.title} body={ask.body} rows={ask.rows ?? []}
    backOut="Not now" confirm={ask.confirm} variant="primary" pendingLabel="Queueing..." onconfirm={() => ask!.run()} />
{/if}
