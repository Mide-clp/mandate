<!--
  Lifecycle: where the asset is on the mandate's path (skills index: the lifecycle stepper). An ordered list of the
  seven stages, New find to Sold; stages passed are drawn in ink with the day they were reached when the event log has
  it, the current stage carries the 2 px bar and its reason, later stages are muted. A dropped asset shows Dropped after
  the last stage it reached, with who dropped it and why.
  Props: status, events (subject_events, newest first).
-->
<script lang="ts">
  import { STAGES, stageWord, when, cap } from './copy';
  import type { LifeEvent } from './api';
  let { status, events, created }: { status: string; events: LifeEvent[]; created: string } = $props();

  const dropped = $derived(status === 'dropped');
  const reachedAt = $derived.by(() => {
    const m: Record<string, LifeEvent> = {};
    for (const e of [...events].reverse()) m[e.to_status] = e;
    return m;
  });
  /** The furthest stage the asset reached (for a dropped asset, the stage it was dropped from). */
  const at = $derived.by(() => {
    if (!dropped) return Math.max(0, STAGES.indexOf(status as (typeof STAGES)[number]));
    const from = reachedAt.dropped?.from_status;
    const i = from ? STAGES.indexOf(from as (typeof STAGES)[number]) : -1;
    return i >= 0 ? i : Math.max(-1, ...STAGES.map((s, k) => (reachedAt[s] ? k : -1)));
  });
  const actor = (a: string | null) => (a === 'console' || a === 'you' ? 'you' : a ? a : 'the desk');
</script>

<ol class="steps" data-component="Lifecycle" aria-label="Stage">
  {#each STAGES as s, i (s)}
    {@const state = i < at || (dropped && i === at) ? 'passed' : i === at && !dropped ? 'current' : 'later'}
    <li class="step" data-state={state} aria-current={state === 'current' ? 'step' : undefined}>
      <span class="dot" aria-hidden="true"></span>
      <span class="word">{stageWord(s)}</span>
      <span class="meta t-caption">
        {#if reachedAt[s]}{when(reachedAt[s].ts)}{:else if i === 0 && state !== 'later'}{when(created)}{/if}
      </span>
      {#if state === 'current' && reachedAt[s]?.reason}<span class="reason t-caption">{cap(reachedAt[s].reason ?? '')}</span>{/if}
    </li>
    {#if dropped && i === at}
      <li class="step" data-state="dropped" aria-current="step">
        <span class="dot" aria-hidden="true"></span>
        <span class="word">Dropped</span>
        <span class="meta t-caption">{reachedAt.dropped ? when(reachedAt.dropped.ts) : ''}</span>
        <span class="reason t-caption">{reachedAt.dropped ? `By ${actor(reachedAt.dropped.actor)}${reachedAt.dropped.reason ? `: ${reachedAt.dropped.reason}` : '.'}` : 'Failed safety checks, screened out, or rejected.'}</span>
      </li>
    {/if}
  {/each}
</ol>

<style>
  .steps { display: grid; margin: 0; position: relative; }
  .step { position: relative; display: grid; grid-template-columns: 16px minmax(0, 1fr) auto; column-gap: var(--size-3); align-items: baseline; padding: 6px 0 6px var(--size-2); border-left: 2px solid transparent; }
  .step::before { content: ""; position: absolute; left: 15px; top: 0; bottom: 0; width: 1px; background: var(--border-subtle); }
  .step:first-child::before { top: 50%; }
  .step:last-child::before { bottom: 50%; }
  .dot { position: relative; z-index: 1; width: 9px; height: 9px; border-radius: 50%; border: 1.5px solid var(--border); background: var(--bg-app); justify-self: center; align-self: center; }
  .word { font-size: var(--text-secondary); line-height: var(--text-secondary-lh); color: var(--fg-muted); }
  .meta { color: var(--fg-muted); text-align: right; }
  .reason { grid-column: 2 / -1; color: var(--fg-muted); }
  [data-state="passed"] .word { color: var(--fg); }
  [data-state="passed"] .dot { background: var(--fg); border-color: var(--fg); }
  [data-state="current"], [data-state="dropped"] { border-left-color: var(--fg); background: var(--layer-selected); }
  [data-state="current"] .word, [data-state="dropped"] .word { color: var(--fg); font-weight: 500; }
  [data-state="current"] .dot { border-color: var(--fg); box-shadow: 0 0 0 3px var(--bg-app), 0 0 0 4px var(--fg); }
  [data-state="dropped"] .dot { background: var(--fg-danger); border-color: var(--fg-danger); }
</style>
