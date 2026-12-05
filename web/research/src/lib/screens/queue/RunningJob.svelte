<!--
  RunningJob: the stage of the Queue page, the one job the worker is on. The kind as a micro-label beside a breathing
  Live chip, the job's name (a link to its deep dive, else its asset), who is working and on which AI, then the time
  meter: elapsed against how long this kind usually takes, growing with the shared one-second clock, the part past
  the usual time hatched; the spend so far in mono; and, for a deep dive, the StepTrack of its parts. The core
  composes every sentence (doing, sentence); this formats the clock and the money only.
  Never a spinner: a job lasts minutes, so the stage carries time, money and steps instead.
  Props: job (QueueRunning), now (ms, the shared clock).
-->
<script lang="ts">
  import Chip from '#lib/components/Chip.svelte';
  import { formatUsd } from '#lib/money';
  import { elapsed } from '#lib/screens/activity/copy';
  import StepTrack from './StepTrack.svelte';
  import type { QueueRunning } from './api';
  let { job, now }: { job: QueueRunning; now: number } = $props();

  const ms = $derived(Math.max(0, now - Date.parse(job.started_at)));
  const typ = $derived(Math.max(1, job.typical_s) * 1000);
  // The meter's scale: the usual time, or the elapsed time once past it (then the usual part is solid, the rest hatched).
  const span = $derived(Math.max(typ, ms));
  const usual = $derived(Math.min(1, ms / span));
  const mark = $derived(typ / span);
  const href = $derived(job.links.deep_dive ?? job.links.session ?? job.links.asset);
  const cost = $derived(job.unpriced && Number(job.cost_usd) === 0 ? 'no price yet' : `${formatUsd(job.cost_usd)} so far`);
</script>

<article class="run" data-component="RunningJob" data-over={ms > typ ? 'true' : undefined}>
  <p class="top"><span class="t-label kind">{job.word}</span><Chip tone="live" dot>Live</Chip>{#if job.you_queued}<Chip tone="neutral">Yours</Chip>{/if}</p>
  <h3 class="name">{#if href}<a class="u" {href}>{job.title}</a>{:else}{job.title}{/if}</h3>
  <p class="doing">{job.doing}</p>
  <div class="meter" role="meter" aria-label="Time running" aria-valuemin={0} aria-valuemax={Math.round(span / 1000)} aria-valuenow={Math.round(ms / 1000)}
    aria-valuetext={`${elapsed(ms)} of about ${elapsed(typ)}`}>
    <span class="bar" style:--q-run={usual} style:--q-mark={mark}></span>
  </div>
  <p class="figs">
    <span><span class="t-data fig" data-mask>{elapsed(ms)}</span> <span class="t-secondary">of about {elapsed(typ)}{ms > typ ? ', longer than usual' : ''}</span></span>
    <span class="t-data fig">{cost}</span>
  </p>
  {#if job.steps.length}<StepTrack steps={job.steps} />{/if}
</article>

<style>
  .run { display: grid; gap: var(--size-3); min-width: 0; padding: var(--size-4); border: 1px solid var(--fg); border-radius: var(--radius-lg); background: var(--bg-app); }
  .top { display: flex; flex-wrap: wrap; align-items: center; gap: var(--size-2); margin: 0; }
  .kind { color: var(--fg-muted); margin-right: auto; }
  .name { margin: 0; font-size: var(--text-h2); line-height: var(--text-h2-lh); overflow-wrap: anywhere; }
  .u { color: inherit; text-decoration: underline 1px; text-underline-offset: 4px; }
  .doing { margin: 0; color: var(--fg); }
  .meter { position: relative; height: 10px; border-radius: var(--radius-pill); background: var(--bg-subtle); overflow: hidden; }
  .bar { position: absolute; inset: 0; transform: scaleX(var(--q-run)); transform-origin: left; background: var(--fg); }
  @media (prefers-reduced-motion: no-preference) { .bar { transition: transform var(--motion-base) linear; } }
  /* past the usual time: the part beyond the mark is hatched */
  [data-over] .bar { background-image: linear-gradient(90deg, var(--fg) 0 calc(var(--q-mark) * 100%), transparent calc(var(--q-mark) * 100%)),
    repeating-linear-gradient(135deg, var(--fg) 0 3px, var(--bg-subtle) 3px 6px); }
  .figs { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--size-2); margin: 0; }
  .figs > * + *::before { content: "\00B7"; margin-right: var(--size-2); color: var(--fg-muted); font-family: var(--font-sans); }
  .fig { color: var(--fg); }
</style>
