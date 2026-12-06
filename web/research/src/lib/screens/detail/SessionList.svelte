<!--
  SessionList: every AI session of a deep dive, in role order, retries after their first try (alignment: names left, figures mono and right-aligned on one edge). Each row links to its AI session page. The
  header row names the columns once; on hand the figures fold under the name. A step done in code (a stock's
  technicals) says so instead of naming an AI, and what it lacked reads as a plain note line, not an AI failure.
  Props: rows (from bundle.ts sessions()).
-->
<script lang="ts">
  import StatusLozenge, { type Status } from '#lib/components/StatusLozenge.svelte';
  import { errorPlain } from './copy';
  import { who } from '#lib/mandate/me.svelte';
  import { runStatusWord, researcherWord } from '#lib/copy/runs';
  type R = { id: string; roleName: string; providerName: string; model: string | null; status: string; turns: number | null; tool_calls: number; evidence_rows: number; took: string; cost: string; try: number; error: string | null; code?: boolean; note?: string | null };
  let { rows }: { rows: R[] } = $props();
  // an interrupted session (a restart) is back in line: the queued lozenge, with its own word
  const lz = (s: string): Status => (s === 'done' ? 'done' : s === 'failed' ? 'failed' : s === 'running' ? 'running' : s === 'cancelled' ? 'cancelled' : 'queued');
  const lw = (s: string): string | undefined => (s === 'interrupted' ? runStatusWord(s) : undefined);
</script>

<div class="table" data-component="SessionList" data-plain={who.admin ? undefined : 'true'}>
  <div class="row head t-label" aria-hidden="true">
    {#if who.admin}
      <span>Role</span><span>Status</span><span class="num">Steps</span>
      <span class="num">Actions</span><span class="num">Claims</span><span class="num">Took</span><span class="num">Cost</span>
    {:else}
      <span>Researcher</span><span>Status</span><span class="num">Claims found</span>
    {/if}
  </div>
  <ol class="list" data-rows>
  {#each rows as r (r.id)}
    <li><svelte:element this={who.admin ? 'a' : 'div'} class="row body" href={who.admin ? `/research/admin/runs/${r.id}` : undefined} data-row>
      <span class="who" data-col="name">
        <span class="name">{r.roleName}{#if r.try > 1 && who.admin}<span class="muted"> · try {r.try}</span>{/if}</span>
        {#if r.code}<span class="t-secondary muted">{who.admin ? 'Computed in code, no AI' : 'From price data'}</span>
        {:else if who.admin}<span class="t-secondary muted">{r.providerName} · {r.model ?? 'no model recorded'}{#if r.error} · {errorPlain(r.error)?.line}{/if}</span>{/if}
        {#if r.note && who.admin}<span class="t-secondary note" data-note>Note: {r.note}</span>{/if}
      </span>
      <span><StatusLozenge status={lz(r.status)} word={who.admin ? lw(r.status) : researcherWord(r.status)} /></span>
      {#if who.admin}
        <span class="num t-data">{r.turns ?? 'not known'}<span class="sr-only"> steps</span></span>
        <span class="num t-data">{r.tool_calls}<span class="sr-only"> actions</span></span>
      {/if}
      <span class="num t-data">{r.evidence_rows}<span class="sr-only"> claims</span></span>
      {#if who.admin}
        <span class="num t-data"><span class="sr-only">took </span>{r.took}</span>
        <span class="num t-data"><span class="sr-only">cost </span>{r.cost}</span>
      {/if}
    </svelte:element></li>
  {/each}
  </ol>
</div>

<style>
  .table, .list { display: grid; margin: 0; }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) 96px 52px 60px 56px 92px 88px; gap: var(--size-3); align-items: baseline; padding: var(--size-2) var(--size-2); margin: 0 calc(-1 * var(--size-2)); border-bottom: 1px solid var(--border-subtle); }
  .head { color: var(--fg-muted); padding-top: var(--size-3); }
  .body { border-radius: var(--radius-md); }
  a.body { cursor: pointer; }
  a.body:hover, a.body:focus-visible { background: var(--layer-hover); }
  a.body:hover .name { text-decoration: underline; text-underline-offset: 2px; text-decoration-thickness: 1px; }
  .who { display: grid; gap: 2px; min-width: 0; }
  .name { font-weight: 500; }
  .muted { color: var(--fg-muted); font-weight: 400; }
  .who .muted { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .note { color: var(--fg-muted); text-wrap: pretty; }
  .num { text-align: right; }
  @media (width >= 1024px) { [data-plain] .row { grid-template-columns: minmax(0, 1fr) 144px 112px; } }
  @media (width < 1024px) {
    .row { grid-template-columns: minmax(0, 1fr) auto; }
    .head { display: none; }
    .row .num { display: none; }
    .row .num:last-child { display: block; grid-column: 2; }
  }
</style>
