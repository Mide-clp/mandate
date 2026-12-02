<script lang="ts" module>
  export const meta = { title: 'Charts: bars, dots, tubes, lanes', group: 'Charts', note: 'desk, activity, money and settings drawings' };
</script>
<script lang="ts">
  import { Days14, Clippings, JobWaffle, ServicePipes, DayStrip, FailureLine, CauseBars, ActorBars, SessionDots, BillTiles, BudgetTube, StopLanes, VersionStrata, sol } from '../src/charts';
  import { BlockHead } from '../src';
  const t0 = Date.UTC(2026, 10, 8, 0, 0);
  const now = t0 + 14 * 3_600_000;
  const bins = Array.from({ length: 24 }, (_, i) => ({ start: t0 + i * 3_600_000, end: t0 + (i + 1) * 3_600_000, n: [180, 160, 140, 120, 150, 210, 260, 300, 340, 320, 290, 310, 330, 360, 280, 240, 220, 260, 300, 310, 280, 240, 210, 190][i], failed: i % 5 === 0 ? 9 : 0 }));
  let hour = $state(13);
</script>

<div class="grid">
  <section><BlockHead label="Days14" meta="reviews a day" /><Days14 sessions={[22, 31, 28, 30, 35, 29, 33, 31, 27, 30, 34, 36, 32, 31]} ratings={[0, 1, 0, 2, 0, 0, 1, 0, 0, 0, 2, 0, 1, 0]} toWord="today" /></section>
  <section><BlockHead label="Clippings" meta="since you looked" /><Clippings items={[{ text: 'Head trader trimmed WOOF by a third at 2.1x.', unread: true }, { text: 'Entry analyst passed on MOTH: liquidity under the floor.' }, { text: 'Stop rule sold FROG on a liquidity pull.', unread: true }]} /></section>
  <section><BlockHead label="JobWaffle" meta="decisions today" /><JobWaffle done={36} failed={4} okWord="filled" badWord="refused" unitWord="decisions" /></section>
  <section><BlockHead label="ServicePipes" meta="feeds" /><ServicePipes words={{ usable: 'on schedule', paused: 'late', no_key: 'off' }} waitingWord="signals piled" services={[{ name: 'Feed A', state: 'usable', waiting: 0 }, { name: 'Feed B', state: 'usable', waiting: 0 }, { name: 'Feed C', state: 'paused', waiting: 6, word: 'late 4 min' }, { name: 'Feed D', state: 'no_key', waiting: 0 }]} /></section>
  <section><BlockHead label="CauseBars" meta="source expectancy with 90 percent interval" /><CauseBars tone="ink" sort fmt={(n) => sol(n, true)} noneWord="No source has entered a trade yet." groups={[{ cause: 'Channel A', count: 0.012, lo: 0.004, hi: 0.02, note: '14 entered' }, { cause: 'Feed B', count: 0.008, lo: -0.002, hi: 0.016, note: '22 entered' }, { cause: 'Feed C', count: 0.003, lo: 0, hi: 0.009, note: '9 entered' }]} /></section>
  <section><BlockHead label="ActorBars" meta="decisions by role" /><ActorBars rows={[{ name: 'Head trader', n: 31, failed: 0 }, { name: 'Position manager', n: 12, failed: 1 }, { name: 'Entry analyst', n: 9, failed: 2 }]} failWord="refused" /></section>
  <section><BlockHead label="SessionDots" meta="30 days" /><SessionDots runs={Array.from({ length: 30 }, (_, i) => 10 + ((i * 7) % 23))} unitWord="reviews" /></section>
  <section><BlockHead label="BillTiles" meta="fills reconciled" /><BillTiles tones={['success', 'success', 'warning', 'success', 'danger', 'success', 'muted', 'success', 'success', 'success', 'warning', 'success']} words={{ success: 'reconciled', warning: 'pending', muted: 'expired', danger: 'off by more than 25%' }} /></section>
  <section><BlockHead label="BudgetTube" meta="AI budget steps" /><BudgetTube used={0.92} figure="3.68 of 4.00 USD" endWord="AI off" marks={[{ at: 0.9, label: 'AI slower' }, { at: 0.97, label: 'Exits only' }]} /></section>
  <section><BlockHead label="StopLanes" meta="circuit breakers" /><StopLanes lanes={[{ label: 'Daily loss', stop: 1, reading: 0.42, word: '0.042 of 0.100 SOL' }, { label: 'Loss streak', stop: 1, reading: 0.6, word: '3 of 5 losing exits' }, { label: 'Liquidity pull', stop: 0.8, reading: 0.9, crossed: true, word: 'crossed at 13:58' }]} /></section>
  <section><BlockHead label="StopLanes, modes" /><StopLanes mode="abort" /></section>
  <section><BlockHead label="VersionStrata" meta="rule sets" /><VersionStrata rows={[{ label: 'Risk limits', earlier: 2, note: 'v3 · 41 decisions · +0.031 SOL' }, { label: 'Head trader prompt', earlier: 3, note: 'v4 · since 6 Nov' }, { label: 'Rug screen', earlier: 1, note: 'v2' }]} /></section>
</div>
<BlockHead label="DayStrip" meta="signals an hour; pick a bar" />
<DayStrip {bins} bind:selected={hour} label="Signals per hour today" unitWord="signals" failWord="dropped" height={160} />
<BlockHead label="FailureLine" />
<FailureLine {now} g={{ count: 4, sentence: 'Fills expired before they landed', first: new Date(now - 6 * 3_600_000).toISOString(), last: new Date(now - 600_000).toISOString(), times: [now - 600_000, now - 3_600_000, now - 4 * 3_600_000, now - 6 * 3_600_000].map((t) => new Date(t).toISOString()), subjects: ['WOOF', 'MOTH'] }} />

<style>
  .grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--size-8); margin-bottom: var(--size-8); }
  .grid section { display: grid; gap: var(--size-3); align-content: start; min-width: 0; }
  @media (width < 1024px) { .grid { grid-template-columns: 1fr; } }
</style>
