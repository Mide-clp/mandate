<script lang="ts" module>
  export const meta = { title: 'Banner, KillSwitch, ShortcutSheet, CommandBar, TipLayer', group: 'Shell' };
</script>
<script lang="ts">
  import { Banner, KillSwitch, ShortcutSheet, CommandBar, TipLayer, SignInDialog, BlockHead, Button } from '../src';
  let status = $state<'running' | 'stopping' | 'stopped' | 'unknown'>('running');
  let sheet = $state(false);
  let cmd = $state(false);
  let went = $state('');
  let signin = $state(false);
  let signed = $state<string | null>(null);
  const copy = { kind: 'Stop everything', title: 'Stop every app now?', body: 'No jobs run and no AI is called. 3 open positions stay covered by stop rules only.', confirm: 'Stop everything' };
  const resume = { kind: 'Resume', title: 'Resume every app?', body: 'Queued work starts again.', confirm: 'Resume' };
</script>

<TipLayer />
<BlockHead label="Banner" meta="one at a time" />
<div class="stack">
  <Banner kind="paused" inset heading="Halted." text="Trading halted at 14:13 UTC by you. The head trader keeps managing 3 open positions." action={{ label: 'Resume', onclick: () => {} }} />
  <Banner kind="stopped" inset heading="Stopped." text="Kill switch is on: every app is stopped." />
  <Banner kind="stale" inset text="Figures are 3 min old." />
  <Banner kind="unavailable" inset heading="The desk service is not answering." text="Retrying every 10 s. Showing figures as of 14:09." />
  <Banner kind="info" inset text="AI spend is at 92 % of today's $4.00 budget: reviews now run every 10 minutes." />
</div>
<BlockHead label="KillSwitch" meta="two steps, no motion" />
<div class="row">
  <KillSwitch {status} sentence={status === 'stopped' ? 'Every app is stopped.' : 'Every app is running.'} stopCopy={copy} resumeCopy={resume}
    onstop={() => new Promise((r) => setTimeout(() => { status = 'stopped'; r(null); }, 400))} onresume={() => new Promise((r) => setTimeout(() => { status = 'running'; r(null); }, 400))} />
  <Button size="sm" onclick={() => (status = 'unknown')}>Unknown</Button>
</div>
<BlockHead label="Sheets" />
<div class="row">
  <Button onclick={() => (sheet = true)}>Keyboard shortcuts</Button>
  <Button onclick={() => (cmd = true)}>Command bar</Button>
  <Button variant="primary" orb onclick={() => (signin = true)}>Sign in</Button>
  {#if signed}<span class="t-secondary">Sign-in {signed}</span>{/if}
  <span class="t-secondary" title="Designed tip from a title (F)">Hover me for a TipLayer tip</span>
  {#if went}<span class="t-secondary">Went to {went}</span>{/if}
</div>
<ShortcutSheet bind:open={sheet} rows={[
  { group: 'Navigate', label: 'Overview', keys: ['1'] }, { group: 'Navigate', label: 'Book', keys: ['2'] },
  { group: 'On a stage', label: 'Expand the stage', keys: ['f'], where: 'Book', live: false }, { group: 'Anywhere', label: 'Search', keys: ['/', 'mod+k'] },
]} />
<CommandBar bind:open={cmd} label="Meme Desk commands" groups={[
  { id: 'go', heading: 'Go to', items: [{ value: 'go:overview', trail: ['Overview'], kbd: '1', run: () => (went = 'Overview') }, { value: 'go:book', trail: ['Book'], kbd: '2', run: () => (went = 'Book') }, { value: 'go:fills', trail: ['Performance', 'Fills'], run: () => (went = 'Fills') }] },
  { id: 'act', heading: 'Actions', items: [{ value: 'act:theme', trail: ['Switch to Night'], keywords: ['theme'], run: () => (went = 'Night') }] },
]} search={async (q) => [{ value: `tok:${q}`, trail: ['Token', q.toUpperCase()], run: () => (went = q) }]} />

<SignInDialog open={signin} signIn={(t) => new Promise((ok, no) => setTimeout(() => (t === 'wrong' ? no(Object.assign(new Error('401'), { status: 401 })) : ok(null)), 300))}
  onclose={(ok) => { signin = false; signed = ok ? 'done' : 'cancelled'; }} successDetail="This browser stays signed in for 7 days.">
  {#snippet mark()}<span>Meme Desk</span><span class="t-label">Paper</span>{/snippet}
</SignInDialog>

<style>
  .stack { display: grid; gap: var(--size-2); margin: var(--size-3) 0 var(--size-8); }
  .row { display: flex; flex-wrap: wrap; gap: var(--size-3); align-items: center; margin: var(--size-3) 0 var(--size-8); }
</style>
