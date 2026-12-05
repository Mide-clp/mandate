<!--
  StepTrack: where a running deep dive stands, one node per part in the order the worker runs them (the researchers
  the operator chose, the devil's advocate, the final review), joined by a rule that fills as parts finish. A finished
  part is a filled ink node, the part running now a ring with a soft band sweeping across it (1.6 s loop, the stage's
  idle life), a failed part a danger cross, a skipped part a dashed ring, a part not started a hollow ring. The words
  are the core's (QueueStep.label); the short names under the nodes are the same words without "researcher".
  Laid out by its own width: a row on the desk, a list on a phone, so six labels never squeeze or scroll sideways.
  Reduced motion: no sweep; every state stays.
  Props: steps (QueueStep[]).
Shared by platform/ui (decision D23): plain steps with a regressed state (drawn in the loss colour: Meme Desk's Progress) and the words as props;
  short trims a label for under the node. Meme Desk's FillTimeline, GateBoard and decision trail build on it.
  Props also: words (state to word), short (label to short name), label (accessible name).
-->
<script lang="ts">
  import Glyph from '../components/Glyph.svelte';
  type State = 'done' | 'running' | 'failed' | 'skipped' | 'waiting' | 'regressed';
  type QueueStep = { key: string; label: string; state: State; note?: string };
  let { steps, words, short = (l: string) => l.replace(/ researcher$/, ''), label = 'Steps' }: {
    steps: QueueStep[]; words?: Partial<Record<State, string>>; short?: (label: string) => string; label?: string;
  } = $props();
  const STATE_WORD = $derived<Record<State, string>>({ done: 'done', running: 'running now', failed: 'stopped', skipped: 'skipped', waiting: 'not started', regressed: 'regressed', ...words });
  const done = $derived(steps.filter((s) => s.state === 'done' || s.state === 'skipped').length);
</script>

<div class="track" data-component="StepTrack" style:--q-n={steps.length || 1} style:--q-fill={steps.length > 1 ? Math.min(1, done / (steps.length - 1)) : 0}>
  <ol class="steps" aria-label={`${label}, ${done} of ${steps.length} ${STATE_WORD.done}`}>
    {#each steps as s (s.key)}
      <li class="step" data-state={s.state}>
        <span class="node" aria-hidden="true">
          {#if s.state === 'done'}<Glyph name="check" />{:else if s.state === 'failed'}<Glyph name="x" />{:else if s.state === 'regressed'}<Glyph name="arrow-down" />{/if}
        </span>
        <span class="lab"><span class="name">{short(s.label)}</span><span class="t-secondary st">{s.note ?? STATE_WORD[s.state]}</span></span>
        <span class="sr-only">{s.label}, {STATE_WORD[s.state]}</span>
      </li>
    {/each}
  </ol>
</div>

<style>
  .track { container-type: inline-size; }
  .steps { position: relative; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: var(--size-2); margin: 0; padding: 0; list-style: none; }
  /* the rule behind the nodes, and its filled part */
  .steps::before, .steps::after { content: ""; position: absolute; top: 11px; left: calc(50% / var(--q-n, 6)); right: calc(50% / var(--q-n, 6)); height: 2px; background: var(--border-subtle); }
  .steps::after { background: var(--fg); transform: scaleX(var(--q-fill)); transform-origin: left; }
  @media (prefers-reduced-motion: no-preference) { .steps::after { transition: transform var(--motion-base) var(--ease-enter); } }
  .step { position: relative; z-index: 1; display: grid; justify-items: center; gap: var(--size-2); min-width: 0; text-align: center; }
  .node { position: relative; display: inline-grid; place-items: center; width: 24px; height: 24px; border: 2px solid var(--fg-muted); border-radius: var(--radius-pill); background: var(--bg-app); color: var(--bg-app); overflow: hidden; }
  .node :global(svg) { width: 14px; height: 14px; }
  .lab { display: grid; gap: 2px; min-width: 0; }
  .name { font-weight: 500; overflow-wrap: anywhere; }
  .st { color: var(--fg-muted); }
  [data-state="done"] .node { border-color: var(--fg); background: var(--fg); }
  [data-state="running"] .node { border-color: var(--fg); }
  [data-state="running"] .node::after { content: ""; position: absolute; inset: 0; background: var(--fg); opacity: 0.35; }
  @media (prefers-reduced-motion: no-preference) {
    [data-state="running"] .node::after { animation: q-sweep 1600ms var(--ease-in-place) infinite; }
  }
  [data-state="running"] .st { color: var(--fg); }
  [data-state="failed"] .node { border-color: var(--fg-danger); background: var(--fg-danger); }
  [data-state="failed"] .st { color: var(--fg-danger); }
  [data-state="skipped"] .node { border-style: dashed; }
  [data-state="regressed"] .node { border-color: var(--fg-danger); background: var(--bg-app); color: var(--fg-danger); }
  [data-state="regressed"] .st { color: var(--fg-danger); }
  @keyframes -global-q-sweep { from { translate: -100% 0; } to { translate: 100% 0; } }
  /* On a phone the track is a list: node, then the words beside it. */
  @container (width < 520px) {
    .steps { grid-auto-flow: row; grid-auto-columns: auto; gap: var(--size-2); }
    .steps::before { top: 12px; bottom: 12px; left: 11px; right: auto; width: 2px; height: auto; }
    .steps::after { display: none; }
    .step { grid-template-columns: 24px minmax(0, 1fr); justify-items: start; align-items: center; column-gap: var(--size-3); text-align: left; }
    .lab { grid-auto-flow: column; justify-content: start; gap: var(--size-2); }
  }
</style>
