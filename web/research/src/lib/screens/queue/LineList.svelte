<!--
  LineList: Next up, the jobs that are due, in the order the worker will take them. Each row: the place as a large
  mono numeral, the job's name (a link to its deep dive, AI session or asset) with "Yours" on the operator's own, the
  core's place sentence ("4th in line, about 30 minutes"), who queued it and why it sits where it does, a stale
  waiting reason read as history ("Was waiting: ... Ready now."), the links to the asset, the deep dive and the AI
  session, and the two actions: Move to front (a mandate job joins the operator's lane) and Cancel. Both are rung 1:
  the page sends at once and the toast carries Undo.
  Motion (list motion law): the line is system-fed, so rows never move on their own. Only the operator's own act
  animates: the row they moved glides to its new place (FLIP, 280 ms), the row they cancelled collapses (rowOut) and
  an undone cancel opens again (rowIn). Reduced motion: no glide; the collapse is an opacity fade.
  Laid out by its own width: actions sit right of the row on the desk and under it on a phone.
  Props: rows (QueueNext[]), acted (the id the operator just acted on), pending (the action in flight, front:id or
  cancel:id), errors (the inline line under a control whose request failed, by the same key),
  limit (rows shown before "Show all"), total, onfront, oncancel.
-->
<script lang="ts">
  import { flip } from 'svelte/animate';
  import Button from '#lib/components/Button.svelte';
  import Chip from '#lib/components/Chip.svelte';
  import { motion } from '#lib/motion.svelte';
  import { rowIn, rowOut } from '#lib/motion/list';
  import type { QueueNext } from './api';
  import RowLinks from './RowLinks.svelte';

  let { rows, acted = null, pending = null, errors = {}, limit = 25, total, onfront, oncancel }: {
    rows: QueueNext[]; acted?: string | null; pending?: string | null; errors?: Record<string, string>; limit?: number; total: number;
    onfront: (r: QueueNext) => void; oncancel: (r: QueueNext) => void;
  } = $props();
  let all = $state(false);
  const shown = $derived(all ? rows : rows.slice(0, limit));
  const mine = (id: string) => id === acted;
  const leave = (node: Element, id: string) => (mine(id) ? rowOut(node) : { duration: 0 });
  const enter = (node: Element, id: string) => (mine(id) ? rowIn(node) : { duration: 0 });
  const glide = $derived(acted && !motion.reduced ? 280 : 0);
  const href = (r: QueueNext) => r.links.deep_dive ?? r.links.session ?? r.links.asset;
</script>

<div class="line" data-component="LineList">
  <ol class="rows" data-rows>
    {#each shown as r (r.id)}
      <li class="row" data-row={r.id} data-yours={r.you_queued ? 'true' : undefined} animate:flip={{ duration: glide }} in:enter={r.id} out:leave={r.id}>
        <span class="pos t-data" aria-hidden="true">{r.position}</span>
        <div class="main">
          <p class="head">
            <span class="sr-only">{r.position === 1 ? 'Next' : `Number ${r.position}`}: </span>
            {#if href(r)}<a class="name u" href={href(r)}>{r.title}</a>{:else}<span class="name">{r.title}</span>{/if}
            {#if r.you_queued}<Chip tone="neutral">Yours</Chip>{/if}
          </p>
          <p class="place"><span class="t-data">{r.place}</span></p>
          <p class="t-secondary why">{r.by}{r.why ? `. ${r.why}` : ''}.</p>
          {#if r.was_waiting}<p class="t-secondary was" data-interrupted={r.interrupted ? 'true' : undefined}>{r.was_waiting}</p>{/if}
          {#if r.cause}<p class="t-secondary was">Trying again after: {r.cause.toLowerCase()}.</p>{/if}
          <RowLinks links={r.links} />
        </div>
        <div class="acts">
          {#if r.can_front}
            <Button size="sm" variant="neutral" glyph="arrow-up" pending={pending === `front:${r.id}`} pendingLabel="Moving..." error={errors[`front:${r.id}`]} onretry={() => onfront(r)} onclick={() => onfront(r)} data-act="front">Move to front</Button>
          {/if}
          <Button size="sm" variant="ghost" glyph="x" pending={pending === `cancel:${r.id}`} pendingLabel="Cancelling..." error={errors[`cancel:${r.id}`]} onretry={() => oncancel(r)} onclick={() => oncancel(r)} data-act="cancel" aria-label={`Cancel ${r.title}`}>Cancel</Button>
        </div>
      </li>
    {/each}
  </ol>
  {#if rows.length > limit}
    <button type="button" class="more t-secondary" aria-expanded={all} onclick={() => (all = !all)}>{all ? `Show the first ${limit}` : `Show all ${rows.length} in line`}</button>
  {/if}
  {#if total > rows.length}<p class="t-secondary rest">The first {rows.length} of {total} are listed; the rest wait behind them.</p>{/if}
</div>

<style>
  .line { container-type: inline-size; }
  .rows { margin: var(--size-2) 0 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .row { position: relative; display: grid; grid-template-columns: 56px minmax(0, 1fr) auto; align-items: start; column-gap: var(--size-4); padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); background: var(--bg-app); }
  .row[data-yours]::before { content: ""; position: absolute; left: -12px; top: var(--size-3); bottom: var(--size-3); width: 3px; border-radius: var(--radius-pill); background: var(--fg); }
  .pos { font-size: var(--text-h1); line-height: var(--text-h1-lh); color: var(--fg); text-align: right; }
  .row:not([data-yours]) .pos { color: var(--fg-muted); }
  .main { display: grid; gap: 2px; min-width: 0; }
  .main p { margin: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .name { font-weight: 500; overflow-wrap: anywhere; }
  .u { color: inherit; text-decoration: underline 1px; text-underline-offset: 3px; }
  .place { color: var(--fg); }
  .why, .was { color: var(--fg-muted); overflow-wrap: anywhere; }
  .acts { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--size-2); }
  .more { margin-top: var(--size-3); padding: 0; background: none; border: 0; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }
  .rest { margin: var(--size-2) 0 0; color: var(--fg-muted); }
  @container (width < 560px) {
    .row { grid-template-columns: 40px minmax(0, 1fr); row-gap: var(--size-2); }
    .row[data-yours]::before { left: -8px; }
    .pos { font-size: var(--text-h2); line-height: var(--text-h2-lh); }
    .acts { grid-column: 2; justify-content: flex-start; }
  }
</style>
