<script lang="ts" module>
  export const meta = { title: 'Banner variants, KillSwitch label, Screen regions, docked Inspector', group: 'Shell', note: 'measures and words an app sets' };
</script>
<script lang="ts">
  import { Banner, KillSwitch, Screen, Inspector, BlockHead, Button } from '../src';
  let status = $state<'running' | 'stopping' | 'stopped' | 'unknown'>('running');
  let pane = $state(true);
  const stop = { kind: 'STOP SIGNING', title: 'Stop signing now?', body: 'No new transactions are signed. Reading and checks carry on.', confirm: 'Stop signing' };
  const resume = { kind: 'RESUME', title: 'Resume signing?', body: 'Approved transactions can be signed again.', confirm: 'Resume signing' };
</script>

<BlockHead label="Banner variants" meta="bar, strip, note" />
<div class="stack">
  <Banner kind="stale" variant="strip" text="Replaying the edition of 1 Nov. Figures are frozen at 09:00." action={{ label: 'Back to live', onclick: () => {} }} />
  <Banner kind="info" variant="strip" text="A shorter strip for a quiet, standing status." />
  <div class="reading">
    <p class="t-body prose">A reading column with a note in its margin. The note sits beside the paragraph it qualifies and carries its kind as a rule on its leading edge, not as a filled box.</p>
    <Banner kind="info" variant="note" heading="Method." text="Ages are counted from the first trade, not from the listing." />
  </div>
  <Banner kind="paused" variant="note" heading="Paused." text="Sampling resumes at the next checkpoint." />
</div>

<BlockHead label="KillSwitch with its own label" meta="label, resumeLabel, stoppingLabel" />
<div class="row">
  <KillSwitch {status} label="Stop signing" resumeLabel="Resume signing" stoppingLabel="Stopping signing..." sentence={status === 'stopped' ? 'Signing is stopped.' : 'Signing is on.'}
    stopCopy={stop} resumeCopy={resume} onstop={() => new Promise((r) => setTimeout(() => { status = 'stopped'; r(null); }, 300))}
    onresume={() => new Promise((r) => setTimeout(() => { status = 'running'; r(null); }, 300))} />
</div>

<BlockHead label="Screen with the app's own regions" meta="order: clause, evidence, timeline; Inspector width from layout.aside" />
<div class="row"><Button size="sm" onclick={() => (pane = !pane)}>{pane ? 'Close the pane' : 'Open the pane'}</Button></div>
<div class="screen-box">
  <Screen id="regions-demo" title="Policy" main={false} masthead={false} order={['clause', 'timeline', 'evidence']} regionLabels={{ clause: 'Clause', evidence: 'Evidence', timeline: 'Timeline' }}
    regions={{ clause, evidence, timeline }}>
    {#snippet inspector()}
      <Inspector bind:open={pane} mode="docked" width="aside" kind="Evidence" closeLabel="Close the evidence pane">
        <p class="t-body">Three readings support this clause. The latest was taken at 09:00.</p>
      </Inspector>
    {/snippet}
  </Screen>
</div>

{#snippet clause()}<p class="t-heading">Clause 1. Keep at least 20 % in reserve.</p>{/snippet}
{#snippet evidence()}<p class="t-body">Reserve today: 24 %. Holding.</p>{/snippet}
{#snippet timeline()}<p class="t-secondary muted">Written 2 Nov, checked 3 times, holding since.</p>{/snippet}

<style>
  .stack { display: grid; gap: var(--size-3); margin: var(--size-3) 0 var(--size-8); }
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-4); }
  .reading { display: grid; grid-template-columns: minmax(0, var(--layout-prose)) var(--layout-margin-note); gap: var(--size-6); align-items: start; }
  @media (width < 1024px) { .reading { grid-template-columns: minmax(0, 1fr); } }
  .prose { margin: 0; font-family: var(--font-text); }
  .screen-box { border: 1px solid var(--border-subtle); border-radius: var(--radius-md); margin-bottom: var(--size-8); overflow: hidden; }
  .muted { color: var(--fg-muted); }
</style>
