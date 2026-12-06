<!--
  RolePanel: the Deep dive page's detail panel for the selected role (the panel swap). The role,
  its outcome word, the model and AI company, its figures (steps, actions, claims, time, cost), the cause of a failure
  in plain words, every try with a link to its transcript, and the close look that opens the latest try's steps.
  Children swap in 45 ms apart when the role changes.
  A step done in code (a stock's technicals) shows no AI chips, and what it lacked as a note.
  Props: role (label), dir, outcome, tries (session rows from bundle.ts sessions(), oldest first), onlook.
-->
<script lang="ts">
  import StatusLozenge, { type Status } from '#lib/components/StatusLozenge.svelte';
  import { swapIn } from './swap';
  import { errorPlain, providerWord, plural } from './copy';
  import { who } from '#lib/mandate/me.svelte';
  import { runStatusWord, researcherWord } from '#lib/copy/runs';
  type T = { id: string; status: string; model: string | null; provider: string | null; turns: number | null; tool_calls: number; evidence_rows: number; took: string; cost: string; error: string | null; try: number; started_at: string; code?: boolean; note?: string | null };
  let { role, roleKey, dir, word, tries, line }: { role: string; roleKey: string; dir: number; word: string; tries: T[]; line: string } = $props();
  const last = $derived(tries.at(-1) ?? null);
  // an interrupted session (a restart) is back in line: the queued lozenge, with its own word
  const lz = (s: string): Status => (s === 'done' ? 'done' : s === 'failed' ? 'failed' : s === 'running' ? 'running' : s === 'cancelled' ? 'cancelled' : 'queued');
  const lw = (s: string): string | undefined => (s === 'interrupted' ? runStatusWord(s) : undefined);
  const err = $derived(errorPlain(last?.error));
</script>

<article class="card" use:swapIn={{ key: roleKey, dir }} data-block="lede" data-component="RolePanel">
  <p class="t-label eyebrow">{!who.admin ? 'Researcher' : tries.length > 1 ? `${plural(tries.length, 'try', 'tries')}` : 'Role'}</p>
  <h2 class="name">{role}</h2>
  <div class="tags">{#if last}<StatusLozenge status={lz(last.status)} word={who.admin ? lw(last.status) : researcherWord(last.status)} />{:else}<span class="t-caption chip">{word}</span>{/if}{#if last?.code}<span class="t-caption chip">{who.admin ? 'Computed in code, no AI' : 'From price data'}</span>{:else}{#if who.admin}{#if last?.model}<span class="t-caption chip">{last.model}</span>{/if}{#if last?.provider}<span class="t-caption chip">{providerWord(last.provider)}</span>{/if}{/if}{/if}</div>
  {#if who.admin}<p class="lead">{err ? err.line : last?.note ? `Note: ${last.note}` : last ? line : 'This role did not start; the deep dive stopped before it.'}</p>
  {:else if err || !last}<p class="lead">{err ? err.line : 'This researcher did not start.'}</p>{/if}
  {#if last && !who.admin}
    <dl class="figs">
      <div><dt>Claims found</dt><dd class="t-data">{last.evidence_rows}</dd></div>
    </dl>
  {:else if last}
    <h3 class="t-label sect">Latest try</h3>
    <dl class="figs">
      <div><dt>Steps</dt><dd class="t-data">{last.turns ?? 'not known'}</dd></div>
      <div><dt>Actions</dt><dd class="t-data">{last.tool_calls}</dd></div>
      <div><dt>Claims</dt><dd class="t-data">{last.evidence_rows}</dd></div>
      <div class="pair"><div><dt>Took</dt><dd class="t-data">{last.took}</dd></div><div><dt>Cost</dt><dd class="t-data">{last.cost}</dd></div></div>
    </dl>
    {#if err?.code}<p class="t-caption muted">{err.code}</p>{/if}
  {/if}
  {#if tries.length > 1 && who.admin}
    <h3 class="t-label sect">Every try</h3>
    <ol class="tries">
      {#each tries as t (t.id)}
        <li><svelte:element this={who.admin ? 'a' : 'div'} class="try" href={who.admin ? `/research/admin/runs/${t.id}` : undefined}><span>Try {t.try}</span><span class="t-caption muted">{t.status === 'done' ? 'Done' : t.status === 'failed' ? 'Failed' : runStatusWord(t.status)} · {t.took} · {t.cost}</span></svelte:element></li>
      {/each}
    </ol>
  {/if}
  {#if last}
    {#if who.admin}<a class="closeup" href="/research/admin/runs/{last.id}"><b>Close look</b><span class="t-caption muted">Read every step this AI took, as it took them.</span></a>{/if}
  {/if}
</article>

<style>
  .card { display: flex; flex-direction: column; padding-left: 2px; }
  .eyebrow { margin: 0; color: var(--fg-muted); }
  .name { margin: var(--size-1) 0 0; font-size: var(--text-h1); line-height: var(--text-h1-lh); letter-spacing: var(--tracking-h1); }
  .tags { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-1); margin-top: var(--size-3); }
  .chip { padding: 2px var(--size-2); border-radius: var(--radius-pill); background: var(--bg-element); }
  .lead { margin: var(--size-3) 0 0; text-wrap: pretty; }
  .sect { margin: var(--size-4) 0 0; padding-top: var(--size-3); border-top: 1px solid var(--border-subtle); color: var(--fg-muted); }
  .figs { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-3) var(--size-2); margin: var(--size-2) 0 0; }
  .figs dt { color: var(--fg-muted); font-size: var(--text-label); line-height: var(--text-label-lh); }
  .figs dd { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); }
  .muted { color: var(--fg-muted); }
  .figs .pair { grid-column: 1 / -1; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-4); }
  .figs .pair dd { white-space: normal; }
  .tries { display: grid; margin: var(--size-2) 0 0; }
  .tries .try { display: flex; justify-content: space-between; gap: var(--size-2); padding: var(--size-1) var(--size-2); margin: 0 calc(-1 * var(--size-2)); border-radius: var(--radius-md); }
  .tries a.try:hover { background: var(--layer-hover); }
  .closeup { margin-top: var(--size-4); display: grid; gap: 2px; padding: var(--size-3); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); }
  .closeup:hover { border-color: var(--fg); background: var(--layer-selected); }
</style>
