<script lang="ts" module>
  export const meta = { title: 'Charts: wires, terminals, tracks, stacks', group: 'Charts', note: 'live feeds, transcripts, steps, fans, funnels' };
</script>
<script lang="ts">
  import { Wire, SessionTerminal, Terminal, SignalChart, SignalNote, RunningStrip, ScenarioFan, StepTrack, BookStack, SpendChart, ValueHeldChart, Funnel, sol, shortDay, type WireRow, type TermLine, type SessionLine } from '../src/charts';
  import { BlockHead, Columns, Button } from '../src';
  const t0 = Date.UTC(2026, 10, 8, 14, 0);
  const iso = (m: number) => new Date(t0 - m * 60_000).toISOString();
  let n = 0;
  let rows = $state<WireRow[]>([
    { key: 'a', at: iso(1), sentence: 'Feed B: new pool for WOOF passed the screen; a candidate now.', unread: true },
    { key: 'b', at: iso(3), sentence: 'Channel A called PIXEL; dropped: no pool yet.' },
    { key: 'c', at: iso(9), sentence: 'Head trader trimmed MOTH by a third.', cost: '$0.031', duration: '6.1 s' },
    { key: 'd', at: iso(30), sentence: 'Fill for FROG expired before it landed.', error: true, detail: 'Two attempts, the priority fee tier raised once.' },
  ]);
  const add = () => { rows = [{ key: `n${++n}`, at: new Date(t0 + n * 1000).toISOString(), sentence: `Feed A: signal ${n} for TOKEN${n}, passed.`, arrived: Date.now(), unread: true }, ...rows]; };
  const steps: SessionLine[] = [
    { key: '1', at: iso(6), kind: 'start', verb: 'Woke', arg: 'scheduled review, 3 positions' },
    { key: '2', at: iso(5.8), kind: 'tool', verb: 'Read the book', arg: 'exit values and marks' },
    { key: '3', at: iso(5.5), kind: 'tool', verb: 'Asked the position manager', arg: 'WOOF: trim?' },
    { key: '4', at: iso(5.2), kind: 'tool', verb: 'Refused', arg: 'add to MOTH: exposure cap', tone: 'bad' },
    { key: '5', at: iso(5), kind: 'end', verb: 'Done', arg: '2 instructions, $0.031', tone: 'ok' },
  ];
  let cur = $state(0);
  const lines: TermLine[] = [
    { key: 'w', kind: 'dim', text: 'wake: scheduled review at 13:54 UTC' },
    { key: 'c1', kind: 'cmd', text: '> review the book: 3 open positions, 0.214 SOL at exit', detail: 'inputs hash 3f2a', at: '13:54:02' },
    { key: 'o1', kind: 'out', text: 'WOOF is up 2.1x with 1 of 3 invalidations hit; trim a third.' },
    { key: 'k1', kind: 'ok', text: 'instruction sent: trim WOOF 33%, urgency normal' },
    { key: 'r1', kind: 'warn', text: 'add to MOTH refused: exposure cap' },
  ];
  let lost = $state(false);
  const book = Array.from({ length: 14 }, (_, i) => ({ date: new Date(t0 - (13 - i) * 86_400_000).toISOString().slice(0, 10), value: 0.18 + i * 0.003, invested: 0.2 }));
  const bands = [
    { key: 'woof', label: 'WOOF', shade: 0 as const, values: book.map((_, i) => 0.06 + i * 0.002) },
    { key: 'pixel', label: 'PIXEL', shade: 1 as const, values: book.map(() => 0.05) },
    { key: 'moth', label: 'MOTH', shade: 2 as const, values: book.map((_, i) => 0.07 - i * 0.001) },
  ];
  let hot = $state<string | null>(null);
  const spend = Array.from({ length: 14 }, (_, i) => ({ day: new Date(t0 - (13 - i) * 86_400_000).toISOString().slice(0, 10), cost: [2.1, 3.4, 2.8, 3.9, 4.2, 2.2, 1.9, 3.1, 2.7, 3.3, 2.9, 3.6, 2.4, 2.71][i], calls: 30 }));
  let day = $state<string | null>(null);
  const held = Array.from({ length: 20 }, (_, i) => { const qty = i < 6 ? 1000 : i < 14 ? 1500 : 1000; const price = 0.00002 * (1 + i * 0.05); return { day: new Date(t0 - (19 - i) * 86_400_000).toISOString().slice(0, 10), qty, price, value: qty * price, invested: qty * 0.00002, pnl: qty * (price - 0.00002) }; });
</script>

<Columns>
  {#snippet main()}
    <BlockHead label="Wire" meta="role log; one animated arrival a second" />
    <Button size="sm" onclick={add}>Send a signal</Button>
    <Wire {rows} marker={t0 - 2 * 60_000} now={t0} details lineWord={['signal', 'signals']} moreHref="#story=charts-live" limit={6} moreWord="Every signal" />
  {/snippet}
  {#snippet side()}
    <BlockHead label="SignalChart and SignalNote" />
    <Button size="sm" onclick={() => (lost = !lost)}>{lost ? 'Reconnect' : 'Drop the stream'}</Button>
    <SignalChart state={lost ? 'lost' : 'live'} fresh={lost}><p class="big t-data">0.214 SOL</p></SignalChart>
    <SignalNote signal={{ state: lost ? 'lost' : 'live', lostAt: lost ? t0 - 12_000 : null }} now={t0} />
    <BlockHead label="RunningStrip" />
    <RunningStrip now={t0} next="Next review at 14:03 UTC." sessions={[{ key: 'r', kind: 'Review', name: 'Book review', startedAt: iso(1.5), steps: 4, cost: '$0.012 so far', model: 'Model A', lastAction: 'asked the position manager', lastAt: iso(0.2) }]} />
  {/snippet}
</Columns>
<Columns>
  {#snippet main()}
    <BlockHead label="Terminal" meta="types once a session" />
    <div class="tbox"><Terminal {lines} live head="Review 14:02" tail="$0.031" replay="story-review" stream={lost ? 'lost' : 'live'} lostFor={12} /></div>
  {/snippet}
  {#snippet side()}
    <BlockHead label="SessionTerminal" />
    <SessionTerminal lines={steps} bind:current={cur} endWord="end of review" />
  {/snippet}
</Columns>
<BlockHead label="StepTrack" meta="milestones with one regressed" />
<StepTrack label="Milestones" steps={[{ key: 'm0', label: 'M0', state: 'done' }, { key: 'm1', label: 'M1', state: 'done' }, { key: 'm2', label: 'M2', state: 'running' }, { key: 'm3', label: 'M3', state: 'regressed', note: '1 check regressed' }, { key: 'm4', label: 'M4', state: 'waiting' }, { key: 'm5', label: 'M5', state: 'waiting' }]} />
<BlockHead label="Funnel" meta="five gates" />
<Funnel live endWord="Closed" stages={[{ label: 'Signals', n: 212 }, { label: 'Screened', n: 61 }, { label: 'Watching', n: 18 }, { label: 'Open', n: 3 }, { label: 'Closed', n: 6 }]} />
<Columns>
  {#snippet main()}<BlockHead label="SpendChart" meta="AI spend a day" /><SpendChart days={spend} budget={4} bind:cursor={day} today={spend[13].day} label="AI spend by day, 14 days" />{/snippet}
  {#snippet side()}<BlockHead label="BookStack" meta="exposure by position" /><BookStack points={book} {bands} height={160} {hot} onhot={(k) => (hot = k)} />{/snippet}
</Columns>
<Columns>
  {#snippet main()}<BlockHead label="ValueHeldChart" meta="value held in SOL" /><ValueHeldChart days={held} trades={[{ at: 'a', day: held[6].day, side: 'buy', qty_delta: 500, price: held[6].price }, { at: 'b', day: held[14].day, side: 'sell', qty_delta: -500, price: held[14].price }]} fmt={(v) => sol(v)} dayText={(d) => shortDay(d)} investedWord="Entry cost" height={180} axisWidth={88} />{/snippet}
  {#snippet side()}<BlockHead label="ScenarioFan" /><ScenarioFan benchmark="SOL" horizon={7} cases={[{ name: 'bull', probability: 0.25, implied_change_pct: 80, assumption: 'Volume holds and the top holders stay.' }, { name: 'base', probability: 0.5, implied_change_pct: 10, assumption: 'It drifts with the market.' }, { name: 'bear', probability: 0.25, implied_change_pct: -60, assumption: 'The dev wallet sells.' }]} />{/snippet}
</Columns>

<style>
  .big { font-size: var(--text-h1); line-height: var(--text-h1-lh); margin: var(--size-3) 0; }
  .tbox { position: relative; min-height: 280px; }
</style>
