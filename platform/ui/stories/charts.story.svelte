<script lang="ts" module>
  export const meta = { title: 'Charts: sparks, curves, gauges', group: 'Charts', note: 'draw on first sight, figures printed' };
</script>
<script lang="ts">
  import { Sparkline, PriceSpark, PriceChart, BookCurve, EquityCurve, SpendGauge, Orbit, ShareBar, sol, price, shortDay, clockTime, forgetDrawn } from '../src/charts';
  import { BlockHead, Columns } from '../src';
  forgetDrawn();
  // A seeded walk, so the story is the same on each run.
  let seed = 7;
  const rnd = () => { seed = (seed * 16807) % 2147483647; return seed / 2147483647; };
  const t0 = Date.UTC(2026, 10, 8, 0, 0);
  const walk = (n: number, start: number, vol: number) => { let v = start; return Array.from({ length: n }, () => (v = Math.max(start * 0.2, v * (1 + (rnd() - 0.48) * vol)))); };
  const prices = walk(96, 0.0000412, 0.06).map((p, i) => ({ t: t0 + i * 15 * 60_000, p }));
  const line = prices.map((x) => ({ t: x.t, v: x.p }));
  const book = walk(14, 0.21, 0.05).map((v, i) => ({ date: new Date(t0 - (13 - i) * 86_400_000).toISOString().slice(0, 10), value: v, invested: 0.2 }));
  const pnl = walk(30, 0.05, 0.25).map((v, i) => ({ date: new Date(t0 - (29 - i) * 86_400_000).toISOString().slice(0, 10), value: v - 0.05, invested: 0 }));
  let cursor = $state<number | null>(null);
  const sol4 = (n: number | null) => (n === null ? 'n/a' : price(n, 'SOL'));
</script>

<BlockHead label="Sparkline" meta="word sized; traced once a session" />
<p class="row t-body">Score <Sparkline points={[61, 63, 58, null, 66, 70, 72, 71]} key="story-score" /> 71 of 100 · Price <Sparkline points={prices.map((x) => x.p)} key="story-price" clamp={null} label="WOOF price over 24 h, up." /></p>

<Columns>
  {#snippet main()}
    <BlockHead label="PriceChart" meta="hover, drag or arrow keys" />
    <PriceChart points={line} label="WOOF price over 24 h" fmt={(v) => sol4(v)} tick={(t) => clockTime(t)} readout={(t) => `${clockTime(t)} UTC`} height={220} drawKey="story" axisWidth={112} bind:cursor
      rules={[{ v: line[20].v, label: 'Entry' }, { v: line[20].v * 0.6, label: 'Invalidation', tone: 'danger' }]}
      marks={[{ key: 'b', t: line[20].t, letter: 'B', label: 'Bought 0.020 SOL' }, { key: 'a', t: line[44].t, letter: 'A', label: 'Added 0.010 SOL' }, { key: 't', t: line[70].t, letter: 'T', label: 'Trimmed a third', tone: 'ok' }]} />
  {/snippet}
  {#snippet side()}
    <BlockHead label="PriceSpark" meta="dashed entry line" />
    <PriceSpark points={prices} entry={prices[20].p} key="story-spark" label="WOOF since entry" axis fmt={(v) => (v === null ? 'n/a' : price(v, 'SOL'))} entryWord="entry" day={(t) => clockTime(t)} />
  {/snippet}
</Columns>

<div class="grid">
  <section><BlockHead label="BookCurve" meta="14 days" /><BookCurve points={book} axis fmt={(n) => sol(n)} investedWord="put in" /></section>
  <section><BlockHead label="SpendGauge" meta="steps at 90, 97, 100 percent" /><SpendGauge spent={2.71} budget={4} days={[1.2, 2.4, 3.1, 4.3, 2.2, 1.9, 3.8, 3.2, 2.6, 2.9, 3.4, 2.1, 3.9, 2.71]} steps={[0.9, 0.97, 1]} /></section>
  <section><BlockHead label="Orbit" meta="reviews today, specialists around" /><Orbit running={31} live coreLabel="reviews today" services={[{ name: 'Entry analyst', ok: true }, { name: 'Position manager', ok: true }, { name: 'Stop rules', ok: false, word: 'paused by budget' }]} okWord="working" /></section>
  <section><BlockHead label="ShareBar" meta="spend by role" /><ShareBar parts={[{ label: 'Head trader', value: 1.62 }, { label: 'Entry analyst', value: 0.71 }, { label: 'Position manager', value: 0.31 }, { label: 'Screens', value: 0.07 }]} fmt={(n) => `$${n.toFixed(2)}`} /></section>
</div>
<BlockHead label="EquityCurve" meta="realized P&L, 30 days" />
<EquityCurve points={pnl} fmt={(n) => sol(n, true)} day={(d) => shortDay(d)} valueWord="Realized" investedWord="Break even" allowNonPositive />

<style>
  .row { display: flex; gap: var(--size-3); align-items: center; flex-wrap: wrap; margin: var(--size-3) 0 var(--size-8); }
  .grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--size-8); margin: var(--size-8) 0; }
  .grid section { display: grid; gap: var(--size-3); align-content: start; }
  @media (width < 1024px) { .grid { grid-template-columns: 1fr; } }
</style>
