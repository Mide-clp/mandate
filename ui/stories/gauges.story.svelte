<script lang="ts" module>
  export const meta = { title: 'Meters, arcs, ladders, stamps, gauges', group: 'Gauges', note: 'cells ink in, arcs draw, stamps press' };
</script>
<script lang="ts">
  import { ChanceMeter, ScoreArc, ValueScale, StageTallies, StageSwitch, ExitLadder, GainStory, ConditionGauge, ThesisStamp, RollingFigure, EvidenceBalance, BlockHead, Columns, Rate, RecordingSince } from '../src';
  const sol = (v: number) => `${v.toFixed(5)} SOL`;
  let price = $state(0.00052);
  let paused = $state(false);
</script>

<Columns>
  {#snippet main()}
    <BlockHead label="ChanceMeter" meta="ten cells ink in, 30 ms apart" />
    <div class="stack">
      <ChanceMeter p={0.72} />
      <ChanceMeter words="Needs 30 graded decisions (has 6)" cells={30} filled={6} />
      <ChanceMeter words="Waiting 3 of 7 days" cells={7} filled={3} tone="warn" />
      <ChanceMeter p={null} />
    </div>
    <BlockHead label="ExitLadder" meta="price path after entry, read only" />
    <ExitLadder rungs={[{ label: '5 m', price: 0.00044 }, { label: '15 m', price: 0.00049 }, { label: '1 h', price: 0.00061 }, { label: '4 h', price: 0.00072 }, { label: '24 h', price: 0.00058 }]} now={price} ref={{ label: 'Entry', price: 0.00041 }} format={sol} name="WOOF" foot="Paper fills; nothing sells on its own." />
    <BlockHead label="GainStory" />
    <GainStory parts={[{ id: 'in', label: 'Put in', value: 0.17, text: '0.170 SOL' }, { id: 'paper', label: 'At exit, open', value: 0.044, text: '+0.044 SOL' }, { id: 'banked', label: 'Realized today', value: 0.012, text: '+0.012 SOL' }]} sentence="The book is ahead by 0.056 SOL: 0.044 SOL is still open and moves with prices; 0.012 SOL was realized today." />
    <BlockHead label="ConditionGauge" meta="the dot slides from entry to now" />
    <div class="stack">
      <ConditionGauge reading={{ threshold: 20, last_value: 24, value_at_lock: 31 }} op="lt" cond="at_risk" label="Liquidity 24 SOL, fails under 20; was 31 at entry." />
      <ConditionGauge reading={{ threshold: 450, last_value: 412, value_at_lock: 470 }} op="lt" cond="broken" label="Holders 412, fails under 450; was 470 at entry." />
    </div>
    <BlockHead label="EvidenceBalance" />
    <EvidenceBalance rows={[{ stance: 'for', claim: 'Holder count rising for 3 h', source: 'GeckoTerminal' }, { stance: 'for', claim: 'Called by two sources', source: 'Channel A' }, { stance: 'against', claim: 'Dev wallet holds 6 %', source: 'chain' }]} />
  {/snippet}
  {#snippet side()}
    <BlockHead label="Rate" meta="none yet, too few, the rate with its range" />
    <div class="stack" data-testid="rate-states">
      <Rate n={0} noun="grades" none="No grades yet. The first are due 12 Dec." label="Calls right a week later" />
      <Rate k={6} n={20} noun="calls" one="call" what="right a week later" label="Calls right a week later" />
      <Rate k={12} n={31} noun="calls" one="call" what="right a week later" label="Calls right a week later" />
      <p class="t-body">Still trading a week later: <Rate inline k={18} n={767} noun="tokens" /></p>
    </div>
    <BlockHead label="RecordingSince" />
    <div class="stack">
      <RecordingSince since="2026-12-04" />
      <RecordingSince since="2026-12-05" verb="Written down" after="61 notes, 20 a week old" />
      <RecordingSince since={null} />
    </div>
    <BlockHead label="ScoreArc" />
    <div class="row"><ScoreArc score={64} /><ScoreArc score={3} max={10} word="rug risk" slug={null} size={112} big /><ScoreArc score={null} /></div>
    <BlockHead label="ThesisStamp and RollingFigure" />
    <div class="row"><ThesisStamp status="intact" /><ThesisStamp status="broken" word="Hit 14:02" size="sm" /></div>
    <p class="t-body">Mark <RollingFigure text={sol(price)} value={price} /> <button type="button" class="plain" onclick={() => (price = +(price * (1 + (Math.random() - 0.45) * 0.1)).toFixed(5))}>Tick</button></p>
    <BlockHead label="ValueScale" />
    <ValueScale value={{ score: 62, word: 'undervalued', band: 'medium confidence', gap_pct: 18, low_pct: 6, high_pct: 31 }} />
    <BlockHead label="StageTallies" />
    <StageTallies stage={{ label: 'Rug screen', today: { in: 42, passed: 9, dropped: 30 }, week: { in: 310, passed: 61, dropped: 228 }, waiting: 3, running: 1, words: { in: 'Screened', passed: 'Passed', dropped: 'Dropped', waiting: 'waiting' } }} />
    <BlockHead label="StageSwitch" />
    <StageSwitch view={{ key: 'entries', label: 'New entries', help: 'The entry analyst buys.', paused, queued: 2, behind: 'candidates waiting', state: paused ? 'Paused by you at 14:02 UTC' : 'Running', confirm: { kind: 'PAPER', title: paused ? 'Resume new entries?' : 'Pause new entries?', body: 'Exits keep running.', confirm: paused ? 'Resume' : 'Pause', back_out: 'Cancel' } }} onset={async (p) => { paused = p; }} />
  {/snippet}
</Columns>

<style>
  .stack { display: grid; gap: var(--size-3); margin: var(--size-3) 0 var(--size-8); }
  .row { display: flex; flex-wrap: wrap; gap: var(--size-4); align-items: center; margin: var(--size-3) 0 var(--size-6); }
  .plain { border: 1px solid var(--border); background: none; color: inherit; border-radius: var(--radius-md); padding: 2px 8px; font: inherit; }
</style>
