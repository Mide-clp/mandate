<!--
  DoneList: the last 24 hours of finished, failed and cancelled jobs, newest first. Each row: a lozenge (Done, Failed,
  Cancelled), the job's name linked to its deep dive, AI session or asset, when it finished (mono, masked: it moves
  with the clock), how long it took and what it cost, and for a failure the plain cause with its fix. A failed deep
  dive, final review or quick screen carries Try this step again (RetryStep, compact, read only when asked, so a list
  of failures never fans out one read per row); its confirm names the cost, the house rung 2.
  A filter in the page decides which rows come in; this lists what it is given.
  Props: rows (QueueDone[]), now (ms), limit.
-->
<script lang="ts">
  import StatusLozenge from '#lib/components/StatusLozenge.svelte';
  import { formatUsd } from '#lib/money';
  import { clockOrDate, elapsed } from '#lib/screens/activity/copy';
  import RetryStep from '#lib/screens/retry/RetryStep.svelte';
  import type { QueueDone } from './api';
  import RowLinks from './RowLinks.svelte';

  let { rows, now, limit = 12 }: { rows: QueueDone[]; now: number; limit?: number } = $props();
  let all = $state(false);
  const shown = $derived(all ? rows : rows.slice(0, limit));
  const href = (r: QueueDone) => r.links.deep_dive ?? r.links.session ?? r.links.asset;
  const WORD = { done: 'Done', failed: 'Failed', cancelled: 'Cancelled' } as const;
  const facts = (r: QueueDone) => [r.took_s !== null ? `took ${elapsed(r.took_s * 1000)}` : '', Number(r.cost_usd) > 0 ? formatUsd(r.cost_usd) : ''].filter(Boolean).join(' · ');
</script>

<div class="done" data-component="DoneList">
  <ul class="rows" data-rows>
    {#each shown as r (r.id)}
      <li class="row" data-row={r.id} data-status={r.status}>
        <p class="head">
          <StatusLozenge status={r.status} word={WORD[r.status]} />
          {#if href(r)}<a class="name u" href={href(r)}>{r.title}</a>{:else}<span class="name">{r.title}</span>{/if}
        </p>
        <p class="t-secondary meta"><span class="t-data" data-mask>{clockOrDate(r.finished_at, now)} UTC</span>{#if facts(r)}<span> · {facts(r)}</span>{/if}</p>
        {#if r.cause}<p class="cause" class:bad={r.status === 'failed'}>{r.cause}.{#if r.fix}<span class="t-secondary fix">&nbsp;{r.fix}</span>{/if}</p>{/if}
        <RowLinks links={r.links} />
        {#if r.status === 'failed' && r.retry}
          <div class="retry"><RetryStep target={r.retry.target} id={r.retry.id} compact preload={false} /></div>
        {/if}
      </li>
    {/each}
  </ul>
  {#if rows.length > limit}
    <button type="button" class="more t-secondary" aria-expanded={all} onclick={() => (all = !all)}>{all ? `Show the first ${limit}` : `Show all ${rows.length}`}</button>
  {/if}
</div>

<style>
  .rows { margin: var(--size-2) 0 0; padding: 0; list-style: none; border-top: 1px solid var(--border-subtle); }
  .row { display: grid; gap: 2px; min-width: 0; padding: var(--size-3) 0; border-bottom: 1px solid var(--border-subtle); }
  .row p { margin: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); }
  .name { font-weight: 500; overflow-wrap: anywhere; }
  .u { color: inherit; text-decoration: underline 1px; text-underline-offset: 3px; }
  .meta { color: var(--fg-muted); }
  .cause { overflow-wrap: anywhere; }
  .bad { color: var(--fg-danger); }
  .fix { color: var(--fg-muted); }
  .retry { margin-top: var(--size-2); }
  .more { margin-top: var(--size-3); padding: 0; background: none; border: 0; color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; cursor: pointer; }
</style>
