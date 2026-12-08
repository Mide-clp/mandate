<script lang="ts" module>
  export const meta = { title: 'Banner, ShortcutSheet, CommandBar', group: 'Shell' };
</script>
<script lang="ts">
  import { Banner, ShortcutSheet, CommandBar, Button } from '../src';
  let sheet = $state(false);
  let cmd = $state(false);
  let went = $state('');
</script>

<h2 class="t-label">Banner</h2>
<div class="stack">
  <Banner kind="paused" inset heading="Halted." text="Trading halted at 14:13 UTC by you. The head trader keeps managing 3 open positions." action={{ label: 'Resume', onclick: () => {} }} />
  <Banner kind="stopped" inset heading="Stopped." text="Kill switch is on: every app is stopped." />
  <Banner kind="stale" inset text="Figures are 3 min old." />
  <Banner kind="unavailable" inset heading="The desk service is not answering." text="Retrying every 10 s. Showing figures as of 14:09." />
  <Banner kind="info" inset text="AI spend is at 92 % of today's $4.00 budget: reviews now run every 10 minutes." />
</div>
<h2 class="t-label">Sheets</h2>
<div class="row">
  <Button onclick={() => (sheet = true)}>Keyboard shortcuts</Button>
  <Button onclick={() => (cmd = true)}>Command bar</Button>
  {#if went}<span class="t-secondary">Went to {went}</span>{/if}
</div>
<ShortcutSheet bind:open={sheet} rows={[
  { group: 'Navigate', label: 'Overview', keys: ['1'] }, { group: 'Navigate', label: 'Book', keys: ['2'] },
  { group: 'On a stage', label: 'Expand the stage', keys: ['f'], where: 'Book', live: false }, { group: 'Anywhere', label: 'Search', keys: ['/', 'mod+k'] },
]} />
<CommandBar bind:open={cmd} label="Example app commands" groups={[
  { id: 'go', heading: 'Go to', items: [{ value: 'go:overview', trail: ['Overview'], kbd: '1', run: () => (went = 'Overview') }, { value: 'go:book', trail: ['Book'], kbd: '2', run: () => (went = 'Book') }, { value: 'go:fills', trail: ['Performance', 'Fills'], run: () => (went = 'Fills') }] },
  { id: 'act', heading: 'Actions', items: [{ value: 'act:theme', trail: ['Switch to Night'], keywords: ['theme'], run: () => (went = 'Night') }] },
]} search={async (q) => [{ value: `tok:${q}`, trail: ['Token', q.toUpperCase()], run: () => (went = q) }]} />

<style>
  .stack { display: grid; gap: var(--size-2); margin: var(--size-3) 0 var(--size-8); }
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-8); }
</style>
