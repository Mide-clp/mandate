<!--
  SessionDetail: the stage's detail panel on Activity, its children arriving one at a time (the Stage staggers them):
  who and on what, status with time and steps, which AI, spend, cause and fix when it stopped, then Close look: the
  selected step's full input, wrapped. A session that stopped gets Try this step again under its cause. Each child is a direct child so the stagger reads in order.
  Props: s (the session), line (the selected terminal line), now.
-->
<script lang="ts">
  import StatusLozenge from '#lib/components/StatusLozenge.svelte';
  import { formatUsd } from '#lib/money';
  import { clockOrDate, elapsed } from './copy';
  import { pretty, companyName, type StageSession, type TermLine } from './session';
  import RawDisclosure from './RawDisclosure.svelte';
  import RetryStep from '#lib/screens/retry/RetryStep.svelte';
  import { isInterrupted, runStatusWord } from '#lib/copy/runs';
  let { s, line, now }: { s: StageSession; line: TermLine | undefined; now: number } = $props();
  const dur = $derived(s.finishedAt ? elapsed(Date.parse(s.finishedAt) - Date.parse(s.startedAt)) : elapsed(now - Date.parse(s.startedAt)));
  // an interrupted session (a restart) is back in line, not stopped: the queued lozenge, no Try again
  const status = $derived(s.live ? 'running' : s.status === 'done' ? 'done' : s.status === 'failed' ? 'failed' : isInterrupted(s.status) ? 'queued' : 'cancelled');
</script>

<p class="t-label k">{s.who}</p>
<h3 class="subj">{s.subject || 'No asset named'}</h3>
<p class="row"><StatusLozenge status={status} word={s.live ? 'Running' : s.status === 'done' ? 'Done' : s.status === 'failed' ? 'Stopped' : isInterrupted(s.status) ? runStatusWord(s.status) : undefined} /><span class="t-data" data-mask={s.live ? '' : undefined}>{dur}</span><span class="t-secondary m">{s.steps} {s.steps === 1 ? 'step' : 'steps'} · {s.actions} {s.actions === 1 ? 'action' : 'actions'}</span></p>
<dl class="facts">
  <div><dt class="t-label">AI</dt><dd>{s.model || 'not known'}{#if s.provider}<span class="m">&nbsp;· {companyName(s.provider)}</span>{/if}</dd></div>
  <div><dt class="t-label">Spend</dt><dd class="t-data">{s.unpriced && (s.costUsd === '0' || !Number(s.costUsd)) ? 'no price yet' : formatUsd(s.costUsd)}</dd></div>
  <div><dt class="t-label">Started</dt><dd class="t-data">{clockOrDate(s.startedAt, now)} UTC</dd></div>
</dl>
{#if s.cause}
  <div class="why"><p class="cause">{s.cause}</p>{#if s.fix}<p class="t-secondary m">{s.fix}</p>{/if}{#if s.raw}<RawDisclosure label="Show the raw error" text={s.raw} />{/if}</div>
{/if}
{#if !s.live && s.status !== 'done' && !isInterrupted(s.status) && s.runId}<RetryStep target="run" id={s.runId} compact preload={false} />{/if}
<div class="close">
  <p class="t-label k">Close look{#if line}&nbsp;· <span class="t-data">{line.at.slice(11, 19)}</span>{/if}</p>
  {#if line?.call}
    <p class="lv">{line.verb}</p>
    <pre class="pre" data-raw>{pretty(line.call.input)}</pre>
  {:else if line}
    <p class="lv">{line.verb}{line.arg ? ` ${line.arg}` : ''}</p>
  {:else}
    <p class="t-secondary m">Pick a step to see what the AI sent.</p>
  {/if}
</div>
<p class="links t-secondary">{#if s.runId}<a href={`/research/admin/runs/${s.runId}`}>Open the session page</a>{/if}{#if s.bundleId}&nbsp;· <a href={`/research/deep-dive/${s.bundleId}`}>Open the deep dive</a>{/if}</p>

<style>
  p, h3, dl { margin: 0; }
  .k { color: var(--fg-muted); }
  .subj { font-size: var(--text-h2); line-height: var(--text-h2-lh); letter-spacing: var(--tracking-h2); overflow-wrap: anywhere; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2) var(--size-3); }
  .m { color: var(--fg-muted); }
  .facts { display: grid; gap: var(--size-1); padding-top: var(--size-2); border-top: 1px solid var(--border-subtle); }
  .facts div { display: grid; grid-template-columns: 64px minmax(0, 1fr); gap: var(--size-3); align-items: baseline; }
  .facts dt { color: var(--fg-muted); }
  .facts dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  .why { display: grid; gap: var(--size-1); padding: var(--size-2) 0 0; border-top: 1px solid var(--border-subtle); }
  .cause { color: var(--fg-danger); font-weight: 500; }
  .close { display: grid; gap: var(--size-1); padding-top: var(--size-2); border-top: 2px solid var(--fg); }
  .lv { font-weight: 500; overflow-wrap: anywhere; }
  .pre { margin: 0; max-height: 220px; overflow: auto; padding: var(--size-2); background: var(--bg-inset); border-radius: var(--radius-md); white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--text-label); line-height: var(--text-label-lh); }
  .links a { color: var(--fg); text-decoration: underline 1px; text-underline-offset: 3px; }
</style>
