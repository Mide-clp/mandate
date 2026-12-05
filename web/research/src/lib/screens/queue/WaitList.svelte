<!--
  WaitList: queued jobs that are not due yet: deferred while an AI service was off or paused, parked after many tries,
  or set to start later, or held because its section is paused in Controls (0032; Open Controls replaces Move to front), or because its stage reached its daily budget (0033; the lozenge reads Waiting for budget). Each row: the job's name, a lozenge (Waiting, Parked, or Ready now when the reason no longer
  holds), the core's sentence (the reason in plain words and when it is tried again), the links, and the actions.
  A job held by an AI service's own cap or switch (13 Oct 2026) reads Waiting for an AI service, with the core's plain
  sentence and the worker's raw reason behind Show the raw reason. The actions:
  Move to front makes a waiting job due at once (its stale reason goes with it), Cancel takes it out. A burst of the
  same kind and reason is not collapsed here: this is the page that lists them; Activity's board is the summary.
  Same motion law as Next up: only the operator's own act animates the row.
  Props: rows (QueueWaiting[]), acted, pending, errors, limit, total, onfront, oncancel.
-->
<script lang="ts">
  import Button from '#lib/components/Button.svelte';
  import StatusLozenge from '#lib/components/StatusLozenge.svelte';
  import { rowIn, rowOut } from '#lib/motion/list';
  import type { QueueWaiting } from './api';
  import RowLinks from './RowLinks.svelte';
  import RawDisclosure from '#lib/screens/activity/RawDisclosure.svelte';

  let { rows, acted = null, pending = null, errors = {}, limit = 12, total, onfront, oncancel }: {
    rows: QueueWaiting[]; acted?: string | null; pending?: string | null; errors?: Record<string, string>; limit?: number; total: number;
    onfront: (r: QueueWaiting) => void; oncancel: (r: QueueWaiting) => void;
  } = $props();
  let all = $state(false);
  const shown = $derived(all ? rows : rows.slice(0, limit));
  const leave = (node: Element, id: string) => (id === acted ? rowOut(node) : { duration: 0 });
  const enter = (node: Element, id: string) => (id === acted ? rowIn(node) : { duration: 0 });
  const href = (r: QueueWaiting) => r.links.deep_dive ?? r.links.session ?? r.links.asset;
</script>

<div class="wait" data-component="WaitList">
  <ul class="rows" data-rows>
    {#each shown as r (r.id)}
      <li class="row" data-row={r.id} data-resolved={r.resolved ? 'true' : undefined} in:enter={r.id} out:leave={r.id}>
        <div class="main">
          <p class="head">
            {#if href(r)}<a class="name u" href={href(r)}>{r.title}</a>{:else}<span class="name">{r.title}</span>{/if}
            <StatusLozenge status={r.resolved ? 'queued' : 'waiting'} word={r.budget ? 'Waiting for budget' : r.service ? 'Waiting for an AI service' : r.held ? 'Paused' : r.resolved ? 'Ready now' : r.parked ? 'Parked' : 'Waiting'} />
          </p>
          <p class="t-secondary sent" data-sentence>{r.sentence}</p>
          {#if r.raw && (r.service || r.raw.includes('over its own cap'))}<RawDisclosure label="Show the raw reason" text={r.raw} />{/if}
          <p class="t-secondary by">{r.by}.</p>
          <RowLinks links={r.links} />
        </div>
        <div class="acts">
          {#if r.held}
          <Button size="sm" variant="neutral" glyph="play" href="/research/admin/controls" data-act="controls">Open Controls</Button>
          {:else}
          <Button size="sm" variant={r.resolved ? 'primary' : 'neutral'} glyph="arrow-up" pending={pending === `front:${r.id}`} pendingLabel="Moving..." error={errors[`front:${r.id}`]} onretry={() => onfront(r)} onclick={() => onfront(r)} data-act="front">Move to front</Button>
          {/if}
          <Button size="sm" variant="ghost" glyph="x" pending={pending === `cancel:${r.id}`} pendingLabel="Cancelling..." error={errors[`cancel:${r.id}`]} onretry={() => oncancel(r)} onclick={() => oncancel(r)} data-act="cancel" aria-label={`Cancel ${r.title}`}>Cancel</Button>
        </div>
      </li>
    {/each}
  </ul>
  {#if rows.length > limit}
    <button type="button" class="more t-secondary" aria-expanded={all} onclick={() => (all = !all)}>{all ? `Show the first ${limit}` : `Show all ${rows.length} waiting`}</button>
  {/if}
  {#if total > rows.length}<p class="t-secondary rest">The first {rows.length} of {total} are listed.</p>{/if}
</div>

<style>
  .wait { container-type: inline-size; }
  .rows { margin: var(--size-2) 0 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: start; column-gap: var(--size-4); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); background: var(--bg-app); }
  .main { display: grid; gap: 2px; min-width: 0; }
  .main p { margin: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .name { font-weight: 500; overflow-wrap: anywhere; }
  .u { color: inherit; text-decoration: underline 1px; text-underline-offset: 3px; }
  .sent { color: var(--fg); overflow-wrap: anywhere; }
  .by { color: var(--fg-muted); }
  .acts { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--size-2); }
  .more { margin-top: var(--size-3); padding: 0; background: none; border: 0; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }
  .rest { margin: var(--size-2) 0 0; color: var(--fg-muted); }
  @container (width < 560px) {
    .row { grid-template-columns: minmax(0, 1fr); row-gap: var(--size-2); }
    .acts { justify-content: flex-start; }
  }
</style>
